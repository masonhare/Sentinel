package store

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"project-sentinel/internal/core"
)

// BaselineMemoryStore is a concurrency-safe in-memory baseline store.
type BaselineMemoryStore struct {
	mu        sync.RWMutex
	snapshots map[string]core.BaselineSnapshot
}

var _ core.BaselineStore = (*BaselineMemoryStore)(nil)

// NewBaselineMemoryStore creates an empty in-memory baseline store.
func NewBaselineMemoryStore() *BaselineMemoryStore {
	return &BaselineMemoryStore{
		snapshots: make(map[string]core.BaselineSnapshot),
	}
}

// Save validates and atomically stores or replaces a baseline snapshot.
func (s *BaselineMemoryStore) Save(ctx context.Context, snapshot core.BaselineSnapshot) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := snapshot.Validate(); err != nil {
		return fmt.Errorf("%w: %v", core.ErrInvalidBaseline, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	s.snapshots[snapshot.DeviceID] = copyBaselineSnapshot(snapshot)
	return nil
}

// GetCurrent returns the current baseline snapshot for deviceID with independent slices.
func (s *BaselineMemoryStore) GetCurrent(ctx context.Context, deviceID string) (core.BaselineSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return core.BaselineSnapshot{}, err
	}
	if strings.TrimSpace(deviceID) == "" {
		return core.BaselineSnapshot{}, core.ErrInvalidDeviceID
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	snap, ok := s.snapshots[deviceID]
	if !ok {
		return core.BaselineSnapshot{}, fmt.Errorf("%w: %q", core.ErrBaselineNotFound, deviceID)
	}
	return copyBaselineSnapshot(snap), nil
}

func copyBaselineSnapshot(snap core.BaselineSnapshot) core.BaselineSnapshot {
	snap.NormalProtocols = append([]string(nil), snap.NormalProtocols...)
	snap.NormalDomains = append([]string(nil), snap.NormalDomains...)
	snap.NormalDestinations = append([]string(nil), snap.NormalDestinations...)
	snap.NormalActivity = append([]core.DailyActivityWindow(nil), snap.NormalActivity...)
	return snap
}
