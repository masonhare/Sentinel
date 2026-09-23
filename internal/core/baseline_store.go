package core

import (
	"context"
	"errors"
)

// ErrBaselineNotFound means no current snapshot exists for the requested device.
// Callers should use errors.Is so implementations can wrap the error with context.
var ErrBaselineNotFound = errors.New("baseline not found")

// ErrInvalidBaseline identifies invalid Save input. Implementations should wrap
// this error with the reason returned by BaselineSnapshot.Validate.
var ErrInvalidBaseline = errors.New("invalid baseline")

// ErrInvalidDeviceID identifies an empty or whitespace-only lookup identifier.
var ErrInvalidDeviceID = errors.New("invalid device id")

// BaselineReader lets detectors retrieve baselines without depending on a
// database or needing permission to save snapshots.
type BaselineReader interface {
	// GetCurrent returns the last successfully saved snapshot for deviceID.
	// Identifiers are matched exactly, without trimming or case conversion.
	// Blank identifiers return ErrInvalidDeviceID; missing devices return
	// ErrBaselineNotFound. On any error, return a zero BaselineSnapshot.
	// Returned slices must be independent of the store's internal data.
	// A context already canceled on entry must return ctx.Err(); implementations
	// must also pass cancellation/deadlines through to their storage operations.
	GetCurrent(ctx context.Context, deviceID string) (BaselineSnapshot, error)
}

// BaselineStore saves and retrieves one current baseline per device.
// Implementations must support concurrent calls. Historical versions, listing,
// database setup and resource cleanup are outside this interface.
type BaselineStore interface {
	BaselineReader

	// Save validates snapshot with BaselineSnapshot.Validate, then atomically
	// replaces the device's current snapshot. Invalid snapshots return an error
	// matching ErrInvalidBaseline and leave the stored snapshot unchanged.
	// Current means the last successful replacement, not the greatest BuiltAt:
	// BuiltAt is metadata, so intentionally restoring an older snapshot is allowed.
	// Concurrent saves use the implementation's serialized replacement order.
	// After success, changes to input slices must not change the stored data.
	// A context already canceled on entry must return ctx.Err() without writing;
	// pass cancellation/deadlines through to storage operations. As with database
	// writes generally, cancellation during a write may race with its commit.
	Save(ctx context.Context, snapshot BaselineSnapshot) error
}
