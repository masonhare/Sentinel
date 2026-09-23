// Package baseline extracts windowed features and builds empirical baselines.
package baseline

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"project-sentinel/internal/core"
)

// ExtractFeatures summarizes observations in [start, end), grouped by device.
// Out-of-window or invalid observations are rejected rather than silently lost.
// Only observed devices are returned; missing samples are not assumed idle.
// Each observation contributes a point activity window, not continuous activity
// between unrelated samples. Results and distinct values are sorted.
func ExtractFeatures(observations []core.Observation, start, end time.Time) ([]core.DeviceFeatures, error) {
	if start.IsZero() || end.IsZero() || !end.After(start) {
		return nil, errors.New("a positive measurement window is required")
	}
	byDevice := make(map[string]*core.DeviceFeatures)
	for i, observation := range observations {
		if err := observation.Validate(); err != nil {
			return nil, fmt.Errorf("observation %d: %w", i, err)
		}
		if observation.ObservedAt.Before(start) || !observation.ObservedAt.Before(end) {
			return nil, fmt.Errorf("observation %d is outside the measurement window", i)
		}
		f := byDevice[observation.DeviceID]
		if f == nil {
			f = &core.DeviceFeatures{DeviceID: observation.DeviceID, WindowStart: start.UTC(), WindowEnd: end.UTC()}
			byDevice[observation.DeviceID] = f
		}
		if observation.Bytes > math.MaxInt64-f.TotalBytes || observation.Connections > math.MaxInt-f.TotalConnections {
			return nil, fmt.Errorf("observation totals overflow for device %q", observation.DeviceID)
		}
		f.TotalBytes += observation.Bytes
		f.TotalConnections += observation.Connections
		f.Destinations = append(f.Destinations, observation.Destination)
		f.Protocols = append(f.Protocols, observation.Protocol)
		instant := observation.ObservedAt.UTC()
		f.ActivityWindows = append(f.ActivityWindows, core.ActivityWindow{Start: instant, End: instant})
	}
	result := make([]core.DeviceFeatures, 0, len(byDevice))
	for _, f := range byDevice {
		f.Destinations = distinct(f.Destinations)
		f.Protocols = distinct(f.Protocols)
		sort.Slice(f.ActivityWindows, func(i, j int) bool { return f.ActivityWindows[i].Start.Before(f.ActivityWindows[j].Start) })
		result = append(result, *f)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].DeviceID < result[j].DeviceID })
	return result, nil
}

// Build produces one snapshot per device from caller-selected normal features.
// All windows must have the same duration, and windows for one device must not
// overlap. Ranges are observed minima/maxima, without anomaly thresholds or
// statistical padding. Gaps in history are not treated as zero traffic.
// Normal activity is the union of UTC hour buckets touched by activity windows.
// builtAt is explicit so fixture evaluations are reproducible.
func Build(features []core.DeviceFeatures, builtAt time.Time) ([]core.BaselineSnapshot, error) {
	if len(features) == 0 || builtAt.IsZero() {
		return nil, errors.New("features and a baseline creation time are required")
	}
	ordered := append([]core.DeviceFeatures(nil), features...)
	duration := ordered[0].WindowEnd.Sub(ordered[0].WindowStart)
	for i, f := range ordered {
		if err := f.Validate(); err != nil {
			return nil, fmt.Errorf("features %d: %w", i, err)
		}
		if f.WindowEnd.Sub(f.WindowStart) != duration {
			return nil, errors.New("feature measurement windows must have equal duration")
		}
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].DeviceID == ordered[j].DeviceID {
			return ordered[i].WindowStart.Before(ordered[j].WindowStart)
		}
		return ordered[i].DeviceID < ordered[j].DeviceID
	})
	result := make([]core.BaselineSnapshot, 0)
	for first := 0; first < len(ordered); {
		f := ordered[first]
		b := core.BaselineSnapshot{
			DeviceID: f.DeviceID, LearnedFrom: f.WindowStart.UTC(), LearnedUntil: f.WindowEnd.UTC(),
			BuiltAt: builtAt.UTC(), MeasurementWindow: duration,
			NormalVolume:      core.ByteRange{Min: f.TotalBytes, Max: f.TotalBytes},
			NormalConnections: core.ConnectionRange{Min: f.TotalConnections, Max: f.TotalConnections},
		}
		var hours [24]bool
		next := first
		for next < len(ordered) && ordered[next].DeviceID == b.DeviceID {
			f = ordered[next]
			if next > first && f.WindowStart.Before(b.LearnedUntil) {
				return nil, fmt.Errorf("overlapping feature windows for device %q", b.DeviceID)
			}
			b.LearnedUntil = f.WindowEnd.UTC()
			b.NormalVolume.Min = min(b.NormalVolume.Min, f.TotalBytes)
			b.NormalVolume.Max = max(b.NormalVolume.Max, f.TotalBytes)
			b.NormalConnections.Min = min(b.NormalConnections.Min, f.TotalConnections)
			b.NormalConnections.Max = max(b.NormalConnections.Max, f.TotalConnections)
			b.NormalDestinations = append(b.NormalDestinations, f.Destinations...)
			for _, activity := range f.ActivityWindows {
				markHours(&hours, activity)
			}
			next++
		}
		b.NormalDestinations = distinct(b.NormalDestinations)
		for hour := 0; hour < 24; {
			if !hours[hour] {
				hour++
				continue
			}
			start := hour
			for hour < 24 && hours[hour] {
				hour++
			}
			b.NormalActivity = append(b.NormalActivity, core.DailyActivityWindow{
				Start: time.Duration(start) * time.Hour, End: time.Duration(hour) * time.Hour,
			})
		}
		if err := b.Validate(); err != nil {
			return nil, fmt.Errorf("built baseline: %w", err)
		}
		result = append(result, b)
		first = next
	}
	return result, nil
}

func markHours(hours *[24]bool, activity core.ActivityWindow) {
	if activity.End.Sub(activity.Start) >= 24*time.Hour {
		for hour := range hours {
			hours[hour] = true
		}
		return
	}
	// Activity endpoints are inclusive, so an endpoint exactly on an hour
	// boundary also marks that hour. Conversion to UTC precedes bucketing.
	for cursor := activity.Start.UTC().Truncate(time.Hour); !cursor.After(activity.End); cursor = cursor.Add(time.Hour) {
		hours[cursor.Hour()] = true
	}
}

func distinct(values []string) []string {
	sort.Strings(values)
	result := values[:0]
	for _, value := range values {
		if len(result) == 0 || result[len(result)-1] != value {
			result = append(result, value)
		}
	}
	return result
}
