// Package timeutil centralizes wire timestamps and duration fallback parsing.
package timeutil

import "time"

// Timestamp formats a UTC timestamp without losing subsecond precision.
func Timestamp(value time.Time) string { return value.UTC().Format(time.RFC3339Nano) }

// ParseTimestamp parses RFC3339 timestamps, returning UTC without accepting local time.
func ParseTimestamp(raw string) (time.Time, error) {
	value, err := time.Parse(time.RFC3339Nano, raw)
	return value.UTC(), err
}

// Duration parses a nonempty duration or returns the caller's existing fallback.
// Callers remain responsible for their own bounds and zero-value policy.
func Duration(raw string, fallback time.Duration) time.Duration {
	if raw == "" {
		return fallback
	}
	value, err := time.ParseDuration(raw)
	if err != nil {
		return fallback
	}
	return value
}
