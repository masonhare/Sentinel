package core

import (
	"context"
	"errors"
	"time"
)

// ErrInvalidObservation identifies invalid observation input. Implementations
// should wrap this error with the reason returned by Observation.Validate.
var ErrInvalidObservation = errors.New("invalid observation")

// ErrInvalidObservationWindow identifies malformed observation time ranges.
var ErrInvalidObservationWindow = errors.New("invalid observation window")

// ObservationReader lets callers query observed behavior without depending on a
// concrete database. Results are for one exact device ID in the half-open
// interval [start, end).
type ObservationReader interface {
	// ListObservations returns observations for deviceID ordered by ObservedAt,
	// then destination, protocol, bytes, and connections. Blank identifiers
	// return ErrInvalidDeviceID. A missing device or empty window returns an
	// empty slice, not an error. Returned slices must be independent of the
	// store's internal data.
	ListObservations(ctx context.Context, deviceID string, start, end time.Time) ([]Observation, error)
}

// ObservationStore saves and retrieves collected observations and aggregate device activity.
type ObservationStore interface {
	ObservationReader
	DeviceReader

	// SaveObservations validates every observation and appends the batch
	// atomically. Invalid observations return an error matching
	// ErrInvalidObservation and leave storage unchanged. An empty batch is a
	// no-op so callers can compose optional sources without special casing.
	SaveObservations(ctx context.Context, observations []Observation) error
}

// ValidateObservationWindow checks the half-open [start, end) query interval.
func ValidateObservationWindow(start, end time.Time) error {
	if start.IsZero() || end.IsZero() || !end.After(start) {
		return ErrInvalidObservationWindow
	}
	return nil
}

// ImportObservationStore adds replay-safe immutable capture imports. Identical
// normalized batches are stored once, retaining duplicate records within a batch.
// Distinct or overlapping captures remain separate imports.
type ImportObservationStore interface {
	SaveImportedObservations(context.Context, []Observation) error
}
