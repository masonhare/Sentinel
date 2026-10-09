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

var (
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

	if existing, ok := s.changes[change.ID]; ok && change.Status == core.StatusDetected && existing.Status != core.StatusDetected {
		change.Status = existing.Status
		change.CreatedAt = existing.CreatedAt
		change.UpdatedAt = existing.UpdatedAt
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
	if err := ctx.Err(); err != nil {
		return core.BehavioralChange{}, err
	}
	if status != core.StatusReviewing && status != core.StatusExplained && status != core.StatusDismissed {
		return core.BehavioralChange{}, core.ErrInvalidReviewStatus
	}
	if now.IsZero() {
		return core.BehavioralChange{}, errors.New("review update time is required")
	}
	if strings.TrimSpace(id) == "" {
		return core.BehavioralChange{}, core.ErrInvalidChangeID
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

// copyChange isolates the mutable evidence slice from the caller or store.
func copyChange(change core.BehavioralChange) core.BehavioralChange {
	change.Evidence = append([]core.Observation(nil), change.Evidence...)
	return change
}
