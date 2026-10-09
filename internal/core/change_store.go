package core

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrChangeNotFound means no behavioral change exists with the specified ID.
	ErrChangeNotFound = errors.New("behavioral change not found")

	// ErrInvalidChange identifies invalid Save input. Implementations should wrap
	// this error with the reason returned by BehavioralChange.Validate.
	ErrInvalidChange = errors.New("invalid behavioral change")

	// ErrInvalidChangeID identifies an empty or whitespace-only change lookup ID.
	ErrInvalidChangeID = errors.New("invalid change id")

	// ErrInvalidReviewStatus means the requested status cannot be transitioned to via triage.
	ErrInvalidReviewStatus = errors.New("review status must be reviewing, explained, or dismissed")
)

// ChangeReader allows querying behavioral changes without update capabilities.
type ChangeReader interface {
	// Get retrieves a behavioral change by ID. Identifiers are matched exactly.
	// Blank identifiers return ErrInvalidChangeID; missing changes return ErrChangeNotFound.
	// Returned changes have independent evidence slices.
	Get(ctx context.Context, id string) (BehavioralChange, error)

	// List returns all behavioral changes ordered by CreatedAt ascending,
	// then by ID ascending when CreatedAt times are equal.
	// Returned changes have independent evidence slices.
	List(ctx context.Context) ([]BehavioralChange, error)
}

// ChangeReviewer updates triage review status of behavioral changes.
type ChangeReviewer interface {
	// UpdateStatus atomically updates only status and audit time, preserving evidence.
	// Only StatusReviewing, StatusExplained, and StatusDismissed are valid target statuses.
	// Repeating the same status is an idempotent no-op returning the existing record.
	// Missing changes return ErrChangeNotFound.
	UpdateStatus(ctx context.Context, id string, status ChangeStatus, now time.Time) (BehavioralChange, error)
}

// ChangeStore persists and retrieves behavioral changes and triage workflow states.
type ChangeStore interface {
	ChangeReader
	ChangeReviewer

	// Save validates change with BehavioralChange.Validate, then saves or updates the record.
	// If a change with the same ID already exists, its record is replaced, maintaining
	// stable key idempotency for duplicate detection cycles.
	// After success, changes to input slices must not change the stored data.
	Save(ctx context.Context, change BehavioralChange) error
}
