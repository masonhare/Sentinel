package store

import (
	"errors"
	"sort"
	"sync"

	"project-sentinel/internal/core"
)

var ErrChangeNotFound = errors.New("behavioral change not found")

// ChangeStore is an in-memory, concurrency-safe store for behavioral changes.
type ChangeStore struct {
	mu      sync.RWMutex
	changes map[string]core.BehavioralChange
}

// NewChangeStore creates an empty in-memory change store.
func NewChangeStore() *ChangeStore {
	return &ChangeStore{
		changes: make(map[string]core.BehavioralChange),
	}
}

// Save validates and upserts a behavioral change by ID, copying its evidence.
func (s *ChangeStore) Save(change core.BehavioralChange) error {
	if err := change.Validate(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.changes[change.ID] = copyChange(change)
	return nil
}

// Get returns a behavioral change by ID with an independent evidence copy.
func (s *ChangeStore) Get(id string) (core.BehavioralChange, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	change, ok := s.changes[id]
	if !ok {
		return core.BehavioralChange{}, ErrChangeNotFound
	}
	return copyChange(change), nil
}

// List returns all behavioral changes ordered by creation time, earliest first,
// then by ID in ascending order when creation times are equal.
// Each returned change has an independent evidence copy.
func (s *ChangeStore) List() []core.BehavioralChange {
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
	return changes
}

// copyChange isolates the mutable evidence slice from the caller or store.
func copyChange(change core.BehavioralChange) core.BehavioralChange {
	change.Evidence = append([]core.Observation(nil), change.Evidence...)
	return change
}
