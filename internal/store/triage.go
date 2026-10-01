package store

import (
	"context"
	"errors"
	"time"

	"project-sentinel/internal/core"
)

var ErrInvalidReviewStatus = errors.New("review status must be reviewing, explained, or dismissed")

// UpdateStatus atomically updates only status and audit time, preserving evidence.
// Any review status can move to another review status; detected is creation-only.
// Repeating the same status is a no-op. now is explicit for repeatable tests.
func (s *ChangeStore) UpdateStatus(ctx context.Context, id string, status core.ChangeStatus, now time.Time) (core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return core.BehavioralChange{}, err
	}
	if status != core.StatusReviewing && status != core.StatusExplained && status != core.StatusDismissed {
		return core.BehavioralChange{}, ErrInvalidReviewStatus
	}
	if now.IsZero() {
		return core.BehavioralChange{}, errors.New("review update time is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return core.BehavioralChange{}, err
	}
	c, ok := s.changes[id]
	if !ok {
		return core.BehavioralChange{}, ErrChangeNotFound
	}
	if c.Status == status {
		return copyChange(c), nil
	}
	c.Status = status
	c.UpdatedAt = now.UTC()
	// Keep audit time increasing even if a clock moves backward or requests
	// obtain timestamps before acquiring the store lock in a different order.
	if !c.UpdatedAt.After(s.changes[id].UpdatedAt) {
		c.UpdatedAt = s.changes[id].UpdatedAt.Add(time.Nanosecond).UTC()
	}
	s.changes[id] = c
	return copyChange(c), nil
}
