package baseline

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"project-sentinel/internal/core"
)

// TrainingSource provides historical observations for baseline training.
type TrainingSource interface {
	core.ObservationReader
	core.DeviceReader
}

// TrainingRequest specifies the requested baseline-learning interval and options.
type TrainingRequest struct {
	Start             time.Time
	End               time.Time
	DeviceID          string // Empty selects all known devices.
	MeasurementWindow time.Duration
}

// TrainingIssue describes a device profile that could not be trained.
type TrainingIssue struct {
	DeviceID string `json:"deviceId,omitempty"`
	Reason   string `json:"reason"`
}

// TrainingReport contains baseline training outcomes and issues.
type TrainingReport struct {
	Start             time.Time       `json:"start"`
	End               time.Time       `json:"end"`
	MeasurementWindow string          `json:"measurementWindow"`
	Trained           []string        `json:"trained"`
	Skipped           []TrainingIssue `json:"skipped"`
	Errors            []TrainingIssue `json:"errors"`
}

// Validate checks the receiver's required fields and value constraints.
func (r TrainingRequest) Validate() error {
	if err := core.ValidateObservationWindow(r.Start, r.End); err != nil {
		return fmt.Errorf("explicit start and end with end > start are required: %w", err)
	}
	if r.DeviceID != "" && strings.TrimSpace(r.DeviceID) == "" {
		return core.ErrInvalidDeviceID
	}
	if r.MeasurementWindow <= 0 {
		return errors.New("measurement window must be positive")
	}
	if !r.Start.Equal(r.Start.Truncate(r.MeasurementWindow)) || !r.End.Equal(r.End.Truncate(r.MeasurementWindow)) {
		return errors.New("start and end must align to complete UTC measurement windows (default: whole hours)")
	}
	return nil
}

// Train replaces one snapshot per valid device. Invalid observations reject that
// device in full, preserving its prior snapshot; other devices may still train.
// Saves are atomic per device, not across the report. Cancellation returns the
// partial report without rolling back snapshots already saved.
func Train(ctx context.Context, source TrainingSource, target core.BaselineStore, request TrainingRequest, builtAt time.Time) (TrainingReport, error) {
	report := TrainingReport{Start: request.Start.UTC(), End: request.End.UTC(), MeasurementWindow: request.MeasurementWindow.String(), Trained: []string{}, Skipped: []TrainingIssue{}, Errors: []TrainingIssue{}}
	fail := func(id string, err error) { report.Errors = append(report.Errors, TrainingIssue{id, err.Error()}) }
	if err := ctx.Err(); err != nil {
		return report, err
	}
	if err := request.Validate(); err != nil {
		fail("", err)
		return report, err
	}
	if source == nil || target == nil || builtAt.IsZero() {
		err := errors.New("observation source, baseline store, and build time are required")
		fail("", err)
		return report, err
	}
	ids := []string{request.DeviceID}
	if request.DeviceID == "" {
		devices, err := source.ListDevices(ctx)
		if err != nil {
			fail("", err)
			return report, err
		}
		ids = nil
		seen := map[string]bool{}
		for _, device := range devices {
			if !seen[device.DeviceID] {
				ids = append(ids, device.DeviceID)
				seen[device.DeviceID] = true
			}
		}
		sort.Strings(ids)
	}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		observations, err := source.ListObservations(ctx, id, request.Start, request.End)
		if err != nil {
			if ctx.Err() != nil {
				return report, ctx.Err()
			}
			fail(id, err)
			continue
		}
		if len(observations) == 0 {
			report.Skipped = append(report.Skipped, TrainingIssue{id, "no observations in selected window"})
			continue
		}
		snapshot, err := trainDevice(ctx, id, observations, request, builtAt)
		if err != nil {
			if ctx.Err() != nil {
				return report, ctx.Err()
			}
			fail(id, err)
			continue
		}
		if err := ctx.Err(); err != nil {
			return report, err
		}
		if err := target.Save(ctx, snapshot); err != nil {
			if ctx.Err() != nil {
				return report, ctx.Err()
			}
			fail(id, err)
			continue
		}
		report.Trained = append(report.Trained, id)
	}
	if len(report.Errors) > 0 {
		return report, errors.New("baseline training failed for one or more devices; see report errors")
	}
	return report, nil
}

func trainDevice(ctx context.Context, id string, observations []core.Observation, r TrainingRequest, builtAt time.Time) (core.BaselineSnapshot, error) {
	groups := map[time.Time][]core.Observation{}
	for i, obs := range observations {
		if err := ctx.Err(); err != nil {
			return core.BaselineSnapshot{}, err
		}
		if err := obs.Validate(); err != nil {
			return core.BaselineSnapshot{}, fmt.Errorf("observation %d: %w", i, err)
		}
		if obs.DeviceID != id || obs.ObservedAt.Before(r.Start) || !obs.ObservedAt.Before(r.End) {
			return core.BaselineSnapshot{}, fmt.Errorf("observation %d does not belong to requested device/window", i)
		}
		start := obs.ObservedAt.UTC().Truncate(r.MeasurementWindow)
		groups[start] = append(groups[start], obs)
	}
	starts := make([]time.Time, 0, len(groups))
	for start := range groups {
		starts = append(starts, start)
	}
	sort.Slice(starts, func(i, j int) bool { return starts[i].Before(starts[j]) })
	var features []core.DeviceFeatures
	for _, start := range starts {
		if err := ctx.Err(); err != nil {
			return core.BaselineSnapshot{}, err
		}
		f, err := ExtractFeatures(groups[start], start, start.Add(r.MeasurementWindow))
		if err != nil {
			return core.BaselineSnapshot{}, err
		}
		features = append(features, f...)
	}
	snapshots, err := Build(features, builtAt.UTC())
	if err != nil {
		return core.BaselineSnapshot{}, err
	}
	return snapshots[0], nil
}
