// Package report builds read-only behavioral audits from stored network metadata.
package report

import (
	"context"
	"errors"
	"fmt"
	"project-sentinel/internal/core"
	"sort"
	"time"
)

const MaxPeriod = 366 * 24 * time.Hour

var ErrPeriod = errors.New("report period must have explicit start < end and be no longer than 366 days")

func ValidatePeriod(start, end time.Time) error {
	if start.IsZero() || end.IsZero() || !end.After(start) || end.Sub(start) > MaxPeriod {
		return ErrPeriod
	}
	return nil
}

type IdentityReader interface {
	DeviceIdentity(string) (string, []string, string)
}
type ObservationReader interface {
	core.ObservationReader
	core.DeviceReader
}
type Summary struct {
	SchemaVersion    int        `json:"schemaVersion"`
	GeneratedAt      time.Time  `json:"generatedAt"`
	Start            time.Time  `json:"start"`
	End              time.Time  `json:"end"`
	ExecutiveSummary string     `json:"executiveSummary"`
	Totals           Totals     `json:"totals"`
	Resolution       Resolution `json:"resolution"`
	Inventory        []Device   `json:"inventory"`
	Findings         []Finding  `json:"findings"`
	Limitations      []string   `json:"limitations"`
}
type Totals struct {
	ActiveIdentities       int                    `json:"activeIdentities"`
	IdentitiesWithBaseline int                    `json:"identitiesWithBaseline"`
	ObservationCount       int                    `json:"observationCount"`
	Bytes                  int64                  `json:"bytes"`
	CollectorConnections   int                    `json:"collectorConnections"`
	Findings               int                    `json:"findings"`
	ByRisk                 map[core.RiskLevel]int `json:"byRisk"`
}
type Resolution struct {
	Detected      int     `json:"detected"`
	Reviewing     int     `json:"reviewing"`
	Explained     int     `json:"explained"`
	Dismissed     int     `json:"dismissed"`
	Annotated     int     `json:"annotated"`
	ClosedPercent float64 `json:"closedPercent"`
}
type Device struct {
	DeviceID             string    `json:"deviceId"`
	Name                 string    `json:"name"`
	NameSource           string    `json:"nameSource,omitempty"`
	FirstObserved        time.Time `json:"firstObserved"`
	LastObserved         time.Time `json:"lastObserved"`
	Observations         int       `json:"observations"`
	Bytes                int64     `json:"bytes"`
	CollectorConnections int       `json:"collectorConnections"`
	Protocols            []string  `json:"protocols"`
	Destinations         []string  `json:"destinations"`
	Baseline             *Baseline `json:"baseline,omitempty"`
	Drift                *Drift    `json:"drift,omitempty"`
}
type Baseline struct {
	Version           string    `json:"version,omitempty"`
	BuiltAt           time.Time `json:"builtAt"`
	LearnedFrom       time.Time `json:"learnedFrom"`
	LearnedUntil      time.Time `json:"learnedUntil"`
	MeasurementWindow string    `json:"measurementWindow"`
	Quality           string    `json:"quality,omitempty"`
	NormalMaxBytes    int64     `json:"normalMaxBytes"`
	BuiltAfterPeriod  bool      `json:"builtAfterPeriod"`
}
type Drift struct {
	NewDestinations                    []string `json:"newDestinations"`
	NewProtocols                       []string `json:"newProtocols"`
	ProtocolComparisonAvailable        bool     `json:"protocolComparisonAvailable"`
	FullAlignedBucketsWithObservations int      `json:"fullAlignedBucketsWithObservations"`
	PeakBucketBytes                    int64    `json:"peakBucketBytes"`
	PeakToNormalMaxRatio               *float64 `json:"peakToNormalMaxRatio,omitempty"`
}
type Finding struct {
	ID                       string            `json:"id"`
	DeviceID                 string            `json:"deviceId"`
	Summary                  string            `json:"summary"`
	Risk                     core.RiskLevel    `json:"risk"`
	Status                   core.ChangeStatus `json:"status"`
	CreatedAt                time.Time         `json:"createdAt"`
	UpdatedAt                time.Time         `json:"updatedAt"`
	EvidenceCount            int               `json:"evidenceCount"`
	DetectionBaselineVersion string            `json:"detectionBaselineVersion,omitempty"`
	Notes                    string            `json:"notes,omitempty"`
	ReviewedBy               string            `json:"reviewedBy,omitempty"`
}

// Generate never updates stores or reruns detection. Statuses and baselines are
// current at generation time; the selected period applies to observations and
// finding creation, not to reconstructed historical review transitions.
func Generate(ctx context.Context, observations ObservationReader, baselines core.BaselineReader, changes core.ChangeReader, identities IdentityReader, start, end, now time.Time) (Summary, error) {
	r := Summary{}
	if err := ValidatePeriod(start, end); err != nil {
		return r, err
	}
	if observations == nil || baselines == nil || changes == nil {
		return r, errors.New("report stores are not configured")
	}
	r = Summary{SchemaVersion: 1, GeneratedAt: now.UTC(), Start: start.UTC(), End: end.UTC(), Inventory: []Device{}, Findings: []Finding{}, Totals: Totals{ByRisk: map[core.RiskLevel]int{core.RiskLow: 0, core.RiskMedium: 0, core.RiskHigh: 0, core.RiskCritical: 0}}, Limitations: []string{
		"Period is [start, end) in UTC. Inventory includes identities with stored observations in this period, not all discovered or physically connected devices.",
		"IPv4/IPv6 identities remain separate. Capture visibility depends on the collection source; these totals do not establish whole-network coverage.",
		"Baseline drift compares stored observations with the current saved baseline, which may postdate the report period. It is descriptive, not a new detection or an as-of historical baseline reconstruction.",
		"Volume uses only complete UTC-aligned measurement buckets within the period that contain observations. Capture coverage is not established; gaps are not counted as zero traffic and partial capture can undercount volume.",
		"Findings are selected by creation time. Their current statuses and notes are read at generation time; closed means explained or dismissed, not a confirmed attack or a historical resolution-time measurement.",
		"Device names are current labels/evidence. Store reads are sequential, so a live capture or concurrent review can change while the report is generated. No AI accuracy or ground-truth score is inferred.",
	}}
	devices, err := observations.ListDevices(ctx)
	if err != nil {
		return Summary{}, err
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].DeviceID < devices[j].DeviceID })
	for _, id := range devices {
		if err := ctx.Err(); err != nil {
			return Summary{}, err
		}
		items, err := observations.ListObservations(ctx, id.DeviceID, start, end)
		if err != nil {
			return Summary{}, err
		}
		d := Device{DeviceID: id.DeviceID, Name: id.DeviceID, Protocols: []string{}, Destinations: []string{}}
		protocols, destinations := map[string]bool{}, map[string]bool{}
		for _, o := range items {
			if o.ObservedAt.Before(start) || !o.ObservedAt.Before(end) {
				continue
			}
			d.Observations++
			d.Bytes += o.Bytes
			d.CollectorConnections += o.Connections
			protocols[o.Protocol] = true
			destinations[o.Destination] = true
			if d.FirstObserved.IsZero() || o.ObservedAt.Before(d.FirstObserved) {
				d.FirstObserved = o.ObservedAt.UTC()
			}
			if o.ObservedAt.After(d.LastObserved) {
				d.LastObserved = o.ObservedAt.UTC()
			}
		}
		if d.Observations == 0 {
			continue
		}
		if identities != nil {
			name, _, source := identities.DeviceIdentity(id.DeviceID)
			if name != "" {
				d.Name, d.NameSource = name, source
			}
		}
		d.Protocols, d.Destinations = sortedKeys(protocols), sortedKeys(destinations)
		baseline, err := baselines.GetCurrent(ctx, id.DeviceID)
		if err == nil {
			if err = baseline.Validate(); err != nil {
				return Summary{}, fmt.Errorf("invalid saved baseline for %s: %w", id.DeviceID, err)
			}
			r.Totals.IdentitiesWithBaseline++
			d.Baseline = &Baseline{Version: baseline.Version, BuiltAt: baseline.BuiltAt.UTC(), LearnedFrom: baseline.LearnedFrom.UTC(), LearnedUntil: baseline.LearnedUntil.UTC(), MeasurementWindow: baseline.MeasurementWindow.String(), Quality: baseline.Quality, NormalMaxBytes: baseline.NormalVolume.Max, BuiltAfterPeriod: !baseline.BuiltAt.Before(end)}
			drift := Drift{NewDestinations: difference(d.Destinations, baseline.NormalDestinations), NewProtocols: []string{}, ProtocolComparisonAvailable: len(baseline.NormalProtocols) > 0}
			if drift.ProtocolComparisonAvailable {
				drift.NewProtocols = difference(d.Protocols, baseline.NormalProtocols)
			}
			buckets := map[time.Time]int64{}
			for _, o := range items {
				bucket := o.ObservedAt.UTC().Truncate(baseline.MeasurementWindow)
				if bucket.Before(start) || bucket.Add(baseline.MeasurementWindow).After(end) || o.ObservedAt.Before(start) || !o.ObservedAt.Before(end) {
					continue
				}
				buckets[bucket] += o.Bytes
			}
			drift.FullAlignedBucketsWithObservations = len(buckets)
			for _, value := range buckets {
				if value > drift.PeakBucketBytes {
					drift.PeakBucketBytes = value
				}
			}
			if len(buckets) > 0 && baseline.NormalVolume.Max > 0 {
				ratio := float64(drift.PeakBucketBytes) / float64(baseline.NormalVolume.Max)
				drift.PeakToNormalMaxRatio = &ratio
			}
			d.Drift = &drift
		} else if !errors.Is(err, core.ErrBaselineNotFound) {
			return Summary{}, err
		}
		r.Totals.Bytes += d.Bytes
		r.Totals.CollectorConnections += d.CollectorConnections
		r.Totals.ObservationCount += d.Observations
		r.Inventory = append(r.Inventory, d)
	}
	r.Totals.ActiveIdentities = len(r.Inventory)
	findings, err := changes.List(ctx)
	if err != nil {
		return Summary{}, err
	}
	for _, f := range findings {
		if err := ctx.Err(); err != nil {
			return Summary{}, err
		}
		if f.CreatedAt.Before(start) || !f.CreatedAt.Before(end) {
			continue
		}
		item := Finding{ID: f.ID, DeviceID: f.DeviceID, Summary: f.Summary, Risk: f.Risk, Status: f.Status, CreatedAt: f.CreatedAt.UTC(), UpdatedAt: f.UpdatedAt.UTC(), EvidenceCount: len(f.Evidence), Notes: f.Notes, ReviewedBy: f.ReviewedBy}
		if f.DetectedBaseline != nil {
			item.DetectionBaselineVersion = f.DetectedBaseline.Version
		}
		r.Findings = append(r.Findings, item)
		r.Totals.ByRisk[f.Risk]++
		switch f.Status {
		case core.StatusDetected:
			r.Resolution.Detected++
		case core.StatusReviewing:
			r.Resolution.Reviewing++
		case core.StatusExplained:
			r.Resolution.Explained++
		case core.StatusDismissed:
			r.Resolution.Dismissed++
		}
		if f.Notes != "" {
			r.Resolution.Annotated++
		}
	}
	sort.Slice(r.Findings, func(i, j int) bool {
		if r.Findings[i].CreatedAt.Equal(r.Findings[j].CreatedAt) {
			return r.Findings[i].ID < r.Findings[j].ID
		}
		return r.Findings[i].CreatedAt.Before(r.Findings[j].CreatedAt)
	})
	r.Totals.Findings = len(r.Findings)
	closed := r.Resolution.Explained + r.Resolution.Dismissed
	if len(r.Findings) > 0 {
		r.Resolution.ClosedPercent = 100 * float64(closed) / float64(len(r.Findings))
	}
	r.ExecutiveSummary = fmt.Sprintf("Recorded %d active address identities and %d bytes in the selected period. %d active identities have a current saved baseline. %d findings were created in the period; %d remain open and %d are currently explained or dismissed.", r.Totals.ActiveIdentities, r.Totals.Bytes, r.Totals.IdentitiesWithBaseline, len(r.Findings), r.Resolution.Detected+r.Resolution.Reviewing, closed)
	if err := ctx.Err(); err != nil {
		return Summary{}, err
	}
	return r, nil
}
func sortedKeys(m map[string]bool) []string {
	r := make([]string, 0, len(m))
	for k := range m {
		r = append(r, k)
	}
	sort.Strings(r)
	return r
}
func difference(values, known []string) []string {
	m := map[string]bool{}
	for _, v := range known {
		m[v] = true
	}
	result := []string{}
	for _, v := range values {
		if !m[v] {
			result = append(result, v)
		}
	}
	return result
}
