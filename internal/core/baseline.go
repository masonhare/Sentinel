package core

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ByteRange is an inclusive range of normal byte totals per measurement window.
type ByteRange struct {
	Min int64
	Max int64
}

// ConnectionRange is an inclusive range of normal connection totals per window.
type ConnectionRange struct {
	Min int
	Max int
}

// DailyActivityWindow represents recurring UTC hours as offsets from midnight.
// Start is inclusive and End is exclusive: 0 <= Start < End <= 24 hours.
// Split overnight activity into two windows (e.g. 22:00–24:00 and 00:00–02:00).
// These recurring windows differ from the dated observations in ActivityWindow.
type DailyActivityWindow struct {
	Start time.Duration
	End   time.Duration
}

// BaselineSnapshot represents normal behavior for one device, not a detector.
// Volume and connection ranges apply to MeasurementWindow-sized intervals;
// consumers must compare like-sized intervals. LearnedFrom/LearnedUntil describe
// the source history as [start, end). BuiltAt records snapshot creation time.
// Destinations are distinct, exact, case-sensitive values. An empty destination
// or activity list means none recorded, not an unrestricted wildcard.
// How normal ranges/windows are learned is the baseline builder's responsibility.
type BaselineSnapshot struct {
	Version            string   `json:",omitempty"`
	SampleWindows      int      `json:",omitempty"`
	ActiveWindows      int      `json:",omitempty"`
	Quality            string   `json:",omitempty"`
	TimingReady        bool     `json:",omitempty"`
	NormalProtocols    []string `json:",omitempty"`
	NormalDomains      []string `json:",omitempty"`
	MedianBytes        int64    `json:",omitempty"`
	P95Bytes           int64    `json:",omitempty"`
	MADBytes           int64    `json:",omitempty"`
	DeviceID           string
	LearnedFrom        time.Time
	LearnedUntil       time.Time
	BuiltAt            time.Time
	MeasurementWindow  time.Duration
	NormalDestinations []string
	NormalVolume       ByteRange
	NormalActivity     []DailyActivityWindow
	NormalConnections  ConnectionRange
}

// Validate checks snapshot consistency without altering caller data.
func (b BaselineSnapshot) Validate() error {
	switch {
	case strings.TrimSpace(b.DeviceID) == "":
		return errors.New("baseline device id is required")
	case b.LearnedFrom.IsZero() || b.LearnedUntil.IsZero():
		return errors.New("baseline source history window is required")
	case !b.LearnedUntil.After(b.LearnedFrom):
		return errors.New("baseline history end must follow start")
	case b.BuiltAt.IsZero():
		return errors.New("baseline creation time is required")
	case b.MeasurementWindow <= 0:
		return errors.New("baseline measurement window must be positive")
	case b.NormalVolume.Min < 0 || b.NormalVolume.Max < b.NormalVolume.Min:
		return errors.New("baseline volume range must be nonnegative and ordered")
	case b.NormalConnections.Min < 0 || b.NormalConnections.Max < b.NormalConnections.Min:
		return errors.New("baseline connection range must be nonnegative and ordered")
	}
	seen := make(map[string]bool, len(b.NormalDestinations))
	for _, destination := range b.NormalDestinations {
		if strings.TrimSpace(destination) == "" || seen[destination] {
			return errors.New("baseline destinations must be nonblank and distinct")
		}
		seen[destination] = true
	}
	for i, window := range b.NormalActivity {
		if window.Start < 0 || window.End > 24*time.Hour || window.End <= window.Start {
			return fmt.Errorf("baseline activity window %d must satisfy 0 <= start < end <= 24h", i)
		}
	}
	return nil
}
