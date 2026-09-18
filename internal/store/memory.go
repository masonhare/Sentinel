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

// Save validates and upserts a behavioral change by ID.
func (s *ChangeStore) Save(change core.BehavioralChange) error {
	if err := change.Validate(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.changes[change.ID] = change
	return nil
}

// Get returns a behavioral change by ID.
func (s *ChangeStore) Get(id string) (core.BehavioralChange, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	change, ok := s.changes[id]
	if !ok {
		return core.BehavioralChange{}, ErrChangeNotFound
	}
	return change, nil
}

// List returns all behavioral changes ordered by creation time.
func (s *ChangeStore) List() []core.BehavioralChange {
	s.mu.RLock()
	defer s.mu.RUnlock()

	changes := make([]core.BehavioralChange, 0, len(s.changes))
	for _, change := range s.changes {
		changes = append(changes, change)
	}

	sort.Slice(changes, func(i, j int) bool {
		return changes[i].CreatedAt.Before(changes[j].CreatedAt)
	})
	return changes
}
