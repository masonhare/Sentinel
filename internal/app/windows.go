package app

import (
	"context"
	"errors"
	"fmt"
	"project-sentinel/internal/core"
	"sort"
	"time"
)

// Automatic windows are UTC-aligned and half-open. Explicit RunCycle windows
// retain their existing validation contract.
func (a *App) detectWindows(ctx context.Context, observations []core.Observation, now time.Time) ([]core.BehavioralChange, error) {
	type window struct {
		device   string
		start    time.Time
		duration time.Duration
	}
	durations := make(map[string]time.Duration)
	groups := make(map[window][]core.Observation)
	for _, obs := range observations {
		duration, ok := durations[obs.DeviceID]
		if !ok {
			duration = time.Hour
			if a.baselineStore != nil {
				snapshot, err := a.baselineStore.GetCurrent(ctx, obs.DeviceID)
				if err == nil {
					if err := snapshot.Validate(); err != nil {
						return nil, fmt.Errorf("invalid baseline: %w", err)
					}
					duration = snapshot.MeasurementWindow
				} else if !errors.Is(err, core.ErrBaselineNotFound) {
					return nil, err
				}
			}
			durations[obs.DeviceID] = duration
		}
		key := window{obs.DeviceID, obs.ObservedAt.UTC().Truncate(duration), duration}
		groups[key] = append(groups[key], obs)
	}
	keys := make([]window, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if !keys[i].start.Equal(keys[j].start) {
			return keys[i].start.Before(keys[j].start)
		}
		return keys[i].device < keys[j].device
	})
	var result []core.BehavioralChange
	for _, key := range keys {
		end := key.start.Add(key.duration)
		detectedAt := now
		if detectedAt.IsZero() {
			detectedAt = end
		}
		changes, err := a.DetectChanges(ctx, groups[key], key.start, end, detectedAt)
		if err != nil {
			return nil, err
		}
		result = append(result, changes...)
	}
	return result, nil
}
