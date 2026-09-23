package core

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ActivityWindow records first and last observed activity, inclusively.
// Equal endpoints represent a single instant, not continuous activity.
type ActivityWindow struct {
	Start time.Time
	End   time.Time
}

// DeviceFeatures summarizes one device over [WindowStart, WindowEnd).
// Timestamps are absolute instants; callers may supply any time zone.
// TotalBytes and TotalConnections are sums within that measurement window.
// Connection frequency is the count divided by the full window duration,
// including inactive time. Destinations and Protocols contain distinct,
// nonblank values, compared exactly (case sensitively), without normalization.
// Empty lists and zero totals can represent an idle device. ActivityWindows
// describe observed activity, not learned normal hours. Extraction from raw
// observations and baseline construction are separate responsibilities.
type DeviceFeatures struct {
	DeviceID         string
	WindowStart      time.Time
	WindowEnd        time.Time
	ActivityWindows  []ActivityWindow
	Destinations     []string
	Protocols        []string
	TotalBytes       int64
	TotalConnections int
}

// Validate checks the feature representation without modifying it.
func (f DeviceFeatures) Validate() error {
	switch {
	case strings.TrimSpace(f.DeviceID) == "":
		return errors.New("feature device id is required")
	case f.WindowStart.IsZero() || f.WindowEnd.IsZero():
		return errors.New("feature measurement window is required")
	case !f.WindowEnd.After(f.WindowStart):
		return errors.New("feature window end must follow start")
	case f.TotalBytes < 0:
		return errors.New("feature bytes cannot be negative")
	case f.TotalConnections < 0:
		return errors.New("feature connections cannot be negative")
	}
	for i, window := range f.ActivityWindows {
		if window.Start.IsZero() || window.End.IsZero() || window.End.Before(window.Start) {
			return fmt.Errorf("activity window %d has missing or reversed timestamps", i)
		}
		if window.Start.Before(f.WindowStart) || !window.End.Before(f.WindowEnd) {
			return fmt.Errorf("activity window %d falls outside the measurement window", i)
		}
	}
	if err := validateFeatureValues("destination", f.Destinations); err != nil {
		return err
	}
	return validateFeatureValues("protocol", f.Protocols)
}

// ConnectionsPerSecond returns the average rate across the measurement window.
func (f DeviceFeatures) ConnectionsPerSecond() (float64, error) {
	if err := f.Validate(); err != nil {
		return 0, err
	}
	return float64(f.TotalConnections) / f.WindowEnd.Sub(f.WindowStart).Seconds(), nil
}

func validateFeatureValues(kind string, values []string) error {
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("feature %s cannot be blank", kind)
		}
		if seen[value] {
			return fmt.Errorf("duplicate feature %s %q", kind, value)
		}
		seen[value] = true
	}
	return nil
}
