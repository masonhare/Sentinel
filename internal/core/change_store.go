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

// ChangeNotificationStore updates notification lifecycle status for a finding.
type ChangeNotificationStore interface {
	UpdateNotification(ctx context.Context, id string, status NotificationStatus, at time.Time, errDetail string) (BehavioralChange, error)
}

// ChangeStore persists and retrieves behavioral changes and triage workflow states.
type ChangeStore interface {
	ChangeReader
	ChangeReviewer
	ChangeAnnotator
	ChangeNotificationStore

	// Save validates change with BehavioralChange.Validate, then saves or updates the record.
	// Duplicate detected records refresh evidence and descriptive fields but atomically
	// preserve annotations, and preserve audit times for reviewed or annotated findings.
	// Review changes should use UpdateReview (or UpdateStatus). Existing annotations
	// are never replaced by Save; clear them explicitly through UpdateReview.
	// After success, changes to input slices must not change the stored data.
	Save(ctx context.Context, change BehavioralChange) error
}

// ReviewUpdate preserves omitted fields; pointers to empty strings clear annotations.
type ReviewUpdate struct {
	Status     *ChangeStatus
	Notes      *string
	ReviewedBy *string
}

// ErrInvalidReviewUpdate identifies a malformed finding review update.
var ErrInvalidReviewUpdate = errors.New("invalid review update")

// Validate checks the receiver's required fields and value constraints.
func (u ReviewUpdate) Validate() error {
	if u.Status == nil && u.Notes == nil && u.ReviewedBy == nil {
		return ErrInvalidReviewUpdate
	}
	if u.Status != nil && *u.Status != StatusReviewing && *u.Status != StatusExplained && *u.Status != StatusDismissed {
		return ErrInvalidReviewStatus
	}
	notes, reviewer := "", ""
	if u.Notes != nil {
		notes = *u.Notes
	}
	if u.ReviewedBy != nil {
		reviewer = *u.ReviewedBy
	}
	if err := ValidateAnnotations(notes, reviewer); err != nil {
		return errors.Join(ErrInvalidReviewUpdate, err)
	}
	return nil
}

// ChangeAnnotator atomically updates supplied review fields while preserving evidence.
type ChangeAnnotator interface {
	UpdateReview(context.Context, string, ReviewUpdate, time.Time) (BehavioralChange, error)
}
