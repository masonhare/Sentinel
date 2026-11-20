package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"project-sentinel/internal/core"
)

// Finding-review errors shared with the core domain contract.
var (
	// ErrChangeNotFound identifies a requested finding that is not stored.
	ErrChangeNotFound      = core.ErrChangeNotFound
	ErrInvalidReviewStatus = core.ErrInvalidReviewStatus
	ErrInvalidChangeID     = core.ErrInvalidChangeID
	ErrInvalidChange       = core.ErrInvalidChange
)

// ChangeMemoryStore is an in-memory, concurrency-safe store for behavioral changes.
type ChangeMemoryStore struct {
	mu      sync.RWMutex
	changes map[string]core.BehavioralChange
}

var _ core.ChangeStore = (*ChangeMemoryStore)(nil)

// NewChangeMemoryStore creates an empty in-memory change store.
func NewChangeMemoryStore() *ChangeMemoryStore {
	return &ChangeMemoryStore{
		changes: make(map[string]core.BehavioralChange),
	}
}

// ChangeStore is an alias for backwards compatibility.
type ChangeStore = ChangeMemoryStore

// NewChangeStore creates an empty in-memory change store.
func NewChangeStore() *ChangeMemoryStore {
	return NewChangeMemoryStore()
}

// Save validates and upserts a behavioral change by ID, copying its evidence.
// Replayed detections preserve an existing review and its audit timestamps.
func (s *ChangeMemoryStore) Save(ctx context.Context, change core.BehavioralChange) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := change.Validate(); err != nil {
		return fmt.Errorf("%w: %v", core.ErrInvalidChange, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if existing, ok := s.changes[change.ID]; ok {
		change.Notes, change.ReviewedBy, change.NotesUpdatedAt = existing.Notes, existing.ReviewedBy, existing.NotesUpdatedAt
		if change.Status == core.StatusDetected && (existing.Status != core.StatusDetected || !existing.NotesUpdatedAt.IsZero()) {
			change.Status = existing.Status
			change.CreatedAt = existing.CreatedAt
			change.UpdatedAt = existing.UpdatedAt
		}
		if change.NotificationStatus == "" || change.NotificationStatus == core.NotificationNone {
			if existing.NotificationStatus != "" && existing.NotificationStatus != core.NotificationNone {
				change.NotificationStatus = existing.NotificationStatus
				change.NotifiedAt = existing.NotifiedAt
				change.NotificationError = existing.NotificationError
			}
		}
	}
	if change.NotificationStatus == "" {
		change.NotificationStatus = core.NotificationNone
	}
	s.changes[change.ID] = copyChange(change)
	return nil
}

// Get returns a behavioral change by ID with an independent evidence copy.
func (s *ChangeMemoryStore) Get(ctx context.Context, id string) (core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return core.BehavioralChange{}, err
	}
	if strings.TrimSpace(id) == "" {
		return core.BehavioralChange{}, core.ErrInvalidChangeID
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	change, ok := s.changes[id]
	if !ok {
		return core.BehavioralChange{}, fmt.Errorf("%w: %q", core.ErrChangeNotFound, id)
	}
	if change.NotificationStatus == "" {
		change.NotificationStatus = core.NotificationNone
	}
	return copyChange(change), nil
}

// List returns all behavioral changes ordered by creation time, earliest first,
// then by ID in ascending order when creation times are equal.
// Each returned change has an independent evidence copy.
func (s *ChangeMemoryStore) List(ctx context.Context) ([]core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	changes := make([]core.BehavioralChange, 0, len(s.changes))
	for _, change := range s.changes {
		if change.NotificationStatus == "" {
			change.NotificationStatus = core.NotificationNone
		}
		changes = append(changes, copyChange(change))
	}

	sort.Slice(changes, func(i, j int) bool {
		if changes[i].CreatedAt.Equal(changes[j].CreatedAt) {
			return changes[i].ID < changes[j].ID
		}
		return changes[i].CreatedAt.Before(changes[j].CreatedAt)
	})
	return changes, nil
}

// UpdateStatus atomically updates only status and audit time, preserving evidence.
// Any review status can move to another review status; detected is creation-only.
// Repeating the same status is an idempotent no-op. now is explicit for repeatable tests.
func (s *ChangeMemoryStore) UpdateStatus(ctx context.Context, id string, status core.ChangeStatus, now time.Time) (core.BehavioralChange, error) {
	return s.UpdateReview(ctx, id, core.ReviewUpdate{Status: &status}, now)
}

// UpdateReview merges the supplied review fields into a stored finding.
func (s *ChangeMemoryStore) UpdateReview(ctx context.Context, id string, update core.ReviewUpdate, now time.Time) (core.BehavioralChange, error) {
	if err := validateReview(ctx, id, update, now); err != nil {
		return core.BehavioralChange{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return core.BehavioralChange{}, err
	}
	c, ok := s.changes[id]
	if !ok {
		return core.BehavioralChange{}, fmt.Errorf("%w: %q", core.ErrChangeNotFound, id)
	}
	notesChanged := update.Notes != nil && *update.Notes != c.Notes || update.ReviewedBy != nil && *update.ReviewedBy != c.ReviewedBy
	statusChanged := update.Status != nil && *update.Status != c.Status
	if !notesChanged && !statusChanged {
		return copyChange(c), nil
	}
	stamp := now.UTC()
	if !stamp.After(c.UpdatedAt) {
		stamp = c.UpdatedAt.Add(time.Nanosecond).UTC()
	}
	if update.Status != nil {
		c.Status = *update.Status
	}
	if update.Notes != nil {
		c.Notes = *update.Notes
	}
	if update.ReviewedBy != nil {
		c.ReviewedBy = *update.ReviewedBy
	}
	if notesChanged {
		c.NotesUpdatedAt = stamp
	}
	c.UpdatedAt = stamp
	s.changes[id] = c
	return copyChange(c), nil
}

// UpdateNotification atomically updates the notification lifecycle fields for a finding.
func (s *ChangeMemoryStore) UpdateNotification(ctx context.Context, id string, status core.NotificationStatus, at time.Time, errDetail string) (core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return core.BehavioralChange{}, err
	}
	if strings.TrimSpace(id) == "" {
		return core.BehavioralChange{}, core.ErrInvalidChangeID
	}
	if !status.Valid() || status == "" {
		return core.BehavioralChange{}, errors.New("invalid notification status")
	}
	stamp := at.UTC()
	if stamp.IsZero() {
		stamp = time.Now().UTC()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	c, ok := s.changes[id]
	if !ok {
		return core.BehavioralChange{}, fmt.Errorf("%w: %q", core.ErrChangeNotFound, id)
	}
	c.NotificationStatus = status
	c.NotifiedAt = stamp
	c.NotificationError = errDetail
	// Notification timestamps are separate from analyst review timestamps.

	s.changes[id] = c
	return copyChange(c), nil
}

func validateReview(ctx context.Context, id string, update core.ReviewUpdate, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := update.Validate(); err != nil {
		return err
	}
	if now.IsZero() {
		return errors.New("review update time is required")
	}
	if strings.TrimSpace(id) == "" {
		return core.ErrInvalidChangeID
	}
	return nil
}

// copyChange isolates the mutable evidence slice from the caller or store.
func copyChange(change core.BehavioralChange) core.BehavioralChange {
	if change.RiskAssessment != nil {
		a := *change.RiskAssessment
		a.Factors = append([]string(nil), a.Factors...)
		change.RiskAssessment = &a
	}
	if change.DetectedBaseline != nil {
		b := copyBaselineSnapshot(*change.DetectedBaseline)
		change.DetectedBaseline = &b
	}
	if change.NotificationStatus == "" {
		change.NotificationStatus = core.NotificationNone
	}
	change.Evidence = append([]core.Observation(nil), change.Evidence...)
	return change
}
