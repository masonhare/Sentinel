package explain

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"project-sentinel/internal/core"
)

// Template explains recorded finding evidence without an external model.
type Template struct{}

// Explain interprets the supplied finding and baseline through this provider.
func (Template) Explain(ctx context.Context, c core.BehavioralChange, b *core.BaselineSnapshot) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if b != nil && (b.DeviceID != c.DeviceID || b.Validate() != nil) {
		return Result{}, fmt.Errorf("invalid baseline context")
	}
	r := Result{ChangeID: c.ID, Source: "template", BaselineAvailable: b != nil}
	prefix := fmt.Sprintf("Recorded finding for %q: %s", clip(c.DeviceID, 256), clip(c.Summary, 1200))
	if strings.HasPrefix(c.ID, "new-device-") {
		prefix = fmt.Sprintf("This finding recorded that no baseline was available for %q when detection ran.", clip(c.DeviceID, 256))
		if b != nil {
			prefix += " A baseline is available now; this does not erase the earlier finding."
		}
	}
	if len(c.Evidence) == 0 {
		r.Text = prefix + " No supporting observations were supplied, so the traffic details cannot be explained. This does not establish malicious activity."
		return r, nil
	}
	total := new(big.Int)
	earliest, latest := c.Evidence[0].ObservedAt, c.Evidence[0].ObservedAt
	for _, o := range c.Evidence {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		if err := o.Validate(); err != nil || o.DeviceID != c.DeviceID {
			return Result{}, fmt.Errorf("invalid finding evidence")
		}
		total.Add(total, big.NewInt(o.Bytes))
		if o.ObservedAt.Before(earliest) {
			earliest = o.ObservedAt
		}
		if o.ObservedAt.After(latest) {
			latest = o.ObservedAt
		}
	}
	detail := fmt.Sprintf(" Supporting evidence contains %d observation(s), totaling %s bytes, from %s to %s UTC.", len(c.Evidence), total.String(), earliest.UTC().Format("2006-01-02 15:04:05"), latest.UTC().Format("2006-01-02 15:04:05"))
	// A finding may include only selected evidence. Never call this a full window's total.
	if b != nil && !strings.HasPrefix(c.ID, "new-device-") {
		if c.DetectedBaseline != nil {
			detail += fmt.Sprintf(" The baseline saved with this detection (version %q) records %d to %d bytes per %s, trained from %s to %s.", b.Version, b.NormalVolume.Min, b.NormalVolume.Max, b.MeasurementWindow, b.LearnedFrom.UTC().Format("2006-01-02T15:04:05Z"), b.LearnedUntil.UTC().Format("2006-01-02T15:04:05Z"))
		} else {
			detail += fmt.Sprintf(" The current baseline records %d to %d bytes per %s; its training period is %s to %s. It may differ from the snapshot used when this finding was detected.", b.NormalVolume.Min, b.NormalVolume.Max, b.MeasurementWindow, b.LearnedFrom.UTC().Format("2006-01-02T15:04:05Z"), b.LearnedUntil.UTC().Format("2006-01-02T15:04:05Z"))
		}
	} else if b == nil {
		detail += " No current baseline snapshot is available for additional comparison."
	}
	r.Text = prefix + detail + " This is a recorded deviation for review, not proof of an attack."
	return r, nil
}

func clip(s string, limit int) string {
	r := []rune(s)
	if len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return s
}

// EvidencePrompt excludes analyst notes and bounds serialized network identifiers.
// Observation times and count are evidence; createdAt is not a packet timestamp.
func EvidencePrompt(c core.BehavioralChange, b *core.BaselineSnapshot) (string, error) {
	local, err := (Template{}).Explain(context.Background(), c, b)
	if err != nil {
		return "", err
	}
	type sample struct {
		Destination string `json:"destination"`
		Protocol    string `json:"protocol"`
		Bytes       int64  `json:"bytes"`
		ObservedAt  string `json:"observedAt"`
	}
	samples := make([]sample, 0)
	for i, o := range c.Evidence {
		if i >= 20 {
			break
		}
		samples = append(samples, sample{clip(o.Destination, 256), clip(o.Protocol, 40), o.Bytes, o.ObservedAt.UTC().Format("2006-01-02T15:04:05.999999999Z")})
	}
	data := map[string]any{"deviceId": clip(c.DeviceID, 256), "recordedSummary": clip(c.Summary, 1200), "groundedSummary": local.Text, "evidenceCount": len(c.Evidence), "evidenceSample": samples, "sampleTruncated": len(c.Evidence) > 20}
	if b != nil {
		destinations := make([]string, 0)
		for i, d := range b.NormalDestinations {
			if i >= 20 {
				break
			}
			destinations = append(destinations, clip(d, 256))
		}
		activity := make([]map[string]string, 0)
		for i, window := range b.NormalActivity {
			if i >= 24 {
				break
			}
			activity = append(activity, map[string]string{"start": window.Start.String(), "end": window.End.String()})
		}
		key := "currentBaseline"
		if c.DetectedBaseline != nil {
			key = "detectionBaseline"
		}
		data[key] = map[string]any{"version": b.Version, "measurementWindow": b.MeasurementWindow.String(), "minimumBytes": b.NormalVolume.Min, "maximumBytes": b.NormalVolume.Max, "destinationSample": destinations, "destinationsTruncated": len(b.NormalDestinations) > 20, "normalActivityUTC": activity, "activityTruncated": len(b.NormalActivity) > 24, "builtAt": b.BuiltAt.UTC()}
	}
	raw, err := json.Marshal(data)
	return string(raw), err
}
