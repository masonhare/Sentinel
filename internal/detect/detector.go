// Package detect compares observations with existing baselines without updating them.
package detect

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"project-sentinel/internal/baseline"
	"project-sentinel/internal/core"
)

// Config contains explicit initial detection policy, not learned parameters.
type Config struct{ VolumeMultiplier int64 }

// DefaultConfig returns the detector's default rule configuration.
func DefaultConfig() Config { return Config{VolumeMultiplier: 3} }

// Detector compares observed traffic with saved baseline profiles.
type Detector struct {
	baselines core.BaselineReader
	config    Config
}

// New initializes this package's service with the supplied dependencies.
func New(reader core.BaselineReader, config Config) (*Detector, error) {
	if reader == nil {
		return nil, errors.New("baseline reader is required")
	}
	if config.VolumeMultiplier < 1 {
		return nil, errors.New("volume multiplier must be at least 1")
	}
	return &Detector{baselines: reader, config: config}, nil
}

// Detect examines one complete [start, end) measurement window. Known devices
// require a baseline of equal measurement duration. now is the record creation
// timestamp; it is explicit for repeatable evaluations. Errors return no partial
// results. Missing baselines mean new devices; other store failures are errors.
func (d *Detector) Detect(ctx context.Context, observations []core.Observation, start, end, now time.Time) ([]core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if now.IsZero() {
		return nil, errors.New("detection time is required")
	}
	features, err := baseline.ExtractFeatures(observations, start, end)
	if err != nil {
		return nil, err
	}
	byDevice := make(map[string][]core.Observation)
	for _, o := range observations {
		o.ObservedAt = o.ObservedAt.UTC()
		byDevice[o.DeviceID] = append(byDevice[o.DeviceID], o)
	}
	for _, evidence := range byDevice {
		sortEvidence(evidence)
	}
	changes := make([]core.BehavioralChange, 0)
	var detectedBaseline *core.BaselineSnapshot
	emit := func(rule, device, detail, summary string, evidence []core.Observation) error {
		// JSON encodes each key part unambiguously. IDs are stable for a rule,
		// device, window, and destination, so retries can replace the same finding.
		keyParts := []string{rule, device, start.UTC().Format(time.RFC3339Nano), end.UTC().Format(time.RFC3339Nano), detail}
		if detectedBaseline != nil && detectedBaseline.Version != "" {
			keyParts = append(keyParts, detectedBaseline.Version)
		}
		key, _ := json.Marshal(keyParts)
		hash := sha256.Sum256(key)
		change := core.BehavioralChange{
			DetectedBaseline: detectedBaseline,
			ID:               fmt.Sprintf("%s-%x", rule, hash), DeviceID: device, Summary: summary,
			Evidence: append([]core.Observation(nil), evidence...), Risk: core.RiskMedium,
			Status: core.StatusDetected, CreatedAt: now.UTC(), UpdatedAt: now.UTC(),
		}
		if err := change.Validate(); err != nil {
			return err
		}
		changes = append(changes, change)
		return nil
	}
	for _, f := range features {
		detectedBaseline = nil
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		evidence := byDevice[f.DeviceID]
		b, err := d.baselines.GetCurrent(ctx, f.DeviceID)
		if err != nil {
			if !errors.Is(err, core.ErrBaselineNotFound) {
				return nil, fmt.Errorf("baseline for %q: %w", f.DeviceID, err)
			}
			if err := emit("new-device", f.DeviceID, "", "New device: no baseline exists for this device.", evidence); err != nil {
				return nil, err
			}
			continue // No normal history exists for the remaining comparisons.
		}
		if err := b.Validate(); err != nil {
			return nil, fmt.Errorf("invalid baseline for %q: %w", f.DeviceID, err)
		}
		if b.DeviceID != f.DeviceID {
			return nil, errors.New("baseline reader returned a different device")
		}
		// A value copy and independently owned slices preserve the exact profile
		// used by this detection even if the active profile is later replaced.
		copyBaseline := b
		copyBaseline.NormalDestinations = append([]string(nil), b.NormalDestinations...)
		copyBaseline.NormalActivity = append([]core.DailyActivityWindow(nil), b.NormalActivity...)
		copyBaseline.NormalDomains = append([]string(nil), b.NormalDomains...)
		copyBaseline.NormalProtocols = append([]string(nil), b.NormalProtocols...)
		detectedBaseline = &copyBaseline
		if b.MeasurementWindow != end.Sub(start) {
			return nil, fmt.Errorf("measurement duration differs from baseline for %q", f.DeviceID)
		}
		known := make(map[string]bool)
		for _, destination := range b.NormalDestinations {
			known[destination] = true
		}
		for _, destination := range f.Destinations {
			if known[destination] {
				continue
			}
			var matching []core.Observation
			for _, o := range evidence {
				if o.Destination == destination {
					matching = append(matching, o)
				}
			}
			if err := emit("new-destination", f.DeviceID, destination, fmt.Sprintf("New destination: %q is absent from the device baseline.", destination), matching); err != nil {
				return nil, err
			}
		}
		// Avoid overflow when multiplying an int64 baseline maximum.
		if b.NormalVolume.Max <= math.MaxInt64/d.config.VolumeMultiplier && f.TotalBytes > b.NormalVolume.Max*d.config.VolumeMultiplier {
			summary := fmt.Sprintf("Volume spike: %d bytes exceeds %dx baseline maximum %d bytes over %s.", f.TotalBytes, d.config.VolumeMultiplier, b.NormalVolume.Max, b.MeasurementWindow)
			if err := emit("volume-spike", f.DeviceID, "", summary, evidence); err != nil {
				return nil, err
			}
		}
		var unusual []core.Observation
		for _, o := range evidence {
			utc := o.ObservedAt.UTC()
			midnight := time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
			offset := utc.Sub(midnight)
			allowed := false
			for _, window := range b.NormalActivity {
				if offset >= window.Start && offset < window.End {
					allowed = true
					break
				}
			}
			if !allowed {
				unusual = append(unusual, o)
			}
		}
		if len(unusual) > 0 {
			if err := emit("unusual-timing", f.DeviceID, "", fmt.Sprintf("Unusual timing: %d observation(s) outside baseline UTC activity windows.", len(unusual)), unusual); err != nil {
				return nil, err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for i := range changes {
		changes[i].Risk, changes[i].RiskAssessment = assessRisk(changes[i], byDevice[changes[i].DeviceID])
	}
	return changes, nil
}

func sortEvidence(values []core.Observation) {
	sort.Slice(values, func(i, j int) bool {
		a, b := values[i], values[j]
		if !a.ObservedAt.Equal(b.ObservedAt) {
			return a.ObservedAt.Before(b.ObservedAt)
		}
		if a.Destination != b.Destination {
			return a.Destination < b.Destination
		}
		if a.Protocol != b.Protocol {
			return a.Protocol < b.Protocol
		}
		if a.Bytes != b.Bytes {
			return a.Bytes < b.Bytes
		}
		return a.Connections < b.Connections
	})
}
