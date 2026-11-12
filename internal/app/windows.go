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
type detectionWindow struct {
	device   string
	start    time.Time
	duration time.Duration
}

func (a *App) detectWindows(ctx context.Context, observations []core.Observation, now time.Time) ([]core.BehavioralChange, error) {
	type window = detectionWindow
	analysisNow := now
	if analysisNow.IsZero() {
		analysisNow = time.Now().UTC()
	}
	durations := make(map[string]time.Duration)
	groups := make(map[window][]core.Observation)
	if a.liveLearning != nil {
		if a.pendingLive == nil {
			a.pendingLive = map[detectionWindow]bool{}
		}
		for key := range a.pendingLive {
			groups[key] = nil
		}
	}
	for _, obs := range observations {
		if a.liveLearning != nil {
			ok, err := a.liveLearning.CanAnalyze(ctx, obs.DeviceID)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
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
				} else if a.liveLearning != nil {
					duration = a.liveLearning.UntrainedWindow()
				}
			}
			durations[obs.DeviceID] = duration
		}
		key := window{obs.DeviceID, obs.ObservedAt.UTC().Truncate(duration), duration}
		groups[key] = append(groups[key], obs)
		if a.liveLearning != nil {
			a.pendingLive[key] = true
			previous := window{obs.DeviceID, key.start.Add(-duration), duration}
			if _, ok := groups[previous]; !ok {
				groups[previous] = nil
			}
			a.pendingLive[previous] = true
		}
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
		if a.liveLearning != nil {
			// Keep the last active window queued even when no later packets arrive.
			// Wait for capture flushes before comparing the final complete total.
			if end.Add(10 * time.Second).After(analysisNow) {
				continue
			}
			delete(a.pendingLive, key)
			if !a.liveLearning.Covered(key.start, end) {
				continue
			}
			if current, err := a.baselineStore.GetCurrent(ctx, key.device); err == nil && current.MeasurementWindow != key.duration {
				continue
			}
		}
		detectedAt := now
		if detectedAt.IsZero() {
			detectedAt = end
		}
		items := groups[key]
		if a.streamingPersists || a.liveLearning != nil {
			// Several flushes can belong to one baseline measurement window.
			// Compare their stored total, rather than only the latest flush.
			var err error
			if a.liveLearning != nil {
				items, err = a.liveLearning.Window(ctx, key.device, key.start, end)
			} else {
				items, err = a.observationStore.ListObservations(ctx, key.device, key.start, end)
			}
			if err != nil {
				return nil, err
			}
		}
		if len(items) == 0 {
			continue
		}
		if a.liveLearning != nil {
			detectedAt = analysisNow
		}
		changes, err := a.DetectChanges(ctx, items, key.start, end, detectedAt)
		if err != nil {
			return nil, err
		}
		result = append(result, changes...)
	}
	return result, nil
}
