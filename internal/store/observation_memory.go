package store

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"project-sentinel/internal/core"
)

// ObservationMemoryStore is a concurrency-safe in-memory observation store.
type ObservationMemoryStore struct {
	mu           sync.RWMutex
	observations []core.Observation
	imports      map[string]bool
}

var _ core.ObservationStore = (*ObservationMemoryStore)(nil)

// NewObservationMemoryStore creates an empty observation store.
func NewObservationMemoryStore() *ObservationMemoryStore {
	return &ObservationMemoryStore{}
}

// SaveObservations validates and atomically appends a batch.
func (s *ObservationMemoryStore) SaveObservations(ctx context.Context, observations []core.Observation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	copied, err := validateAndCopyObservations(observations)
	if err != nil {
		return err
	}
	if len(copied) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.observations = append(s.observations, copied...)
	return nil
}

// ListObservations returns matching observations in deterministic order.
func (s *ObservationMemoryStore) ListObservations(ctx context.Context, deviceID string, start, end time.Time) ([]core.Observation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(deviceID) == "" {
		return nil, core.ErrInvalidDeviceID
	}
	if err := core.ValidateObservationWindow(start, end); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]core.Observation, 0)
	for _, observation := range s.observations {
		if observation.DeviceID == deviceID && !observation.ObservedAt.Before(start) && observation.ObservedAt.Before(end) {
			result = append(result, observation)
		}
	}
	sortObservations(result)
	return result, nil
}

// ListDevices returns aggregate traffic totals for all known devices,
// ordered by DeviceID ascending.
func (s *ObservationMemoryStore) ListDevices(ctx context.Context) ([]core.DeviceTraffic, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	if len(s.observations) == 0 {
		return []core.DeviceTraffic{}, nil
	}

	type aggregate struct {
		lastSeen         time.Time
		totalBytes       int64
		totalConnections int
	}
	deviceMap := make(map[string]*aggregate)
	for _, obs := range s.observations {
		agg, exists := deviceMap[obs.DeviceID]
		if !exists {
			deviceMap[obs.DeviceID] = &aggregate{
				lastSeen:         obs.ObservedAt.UTC(),
				totalBytes:       obs.Bytes,
				totalConnections: obs.Connections,
			}
			continue
		}
		if obs.ObservedAt.After(agg.lastSeen) {
			agg.lastSeen = obs.ObservedAt.UTC()
		}
		agg.totalBytes += obs.Bytes
		agg.totalConnections += obs.Connections
	}

	result := make([]core.DeviceTraffic, 0, len(deviceMap))
	for deviceID, agg := range deviceMap {
		result = append(result, core.DeviceTraffic{
			DeviceID:         deviceID,
			LastSeen:         agg.lastSeen,
			TotalBytes:       agg.totalBytes,
			TotalConnections: agg.totalConnections,
		})
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].DeviceID < result[j].DeviceID
	})

	return result, nil
}

func validateAndCopyObservations(observations []core.Observation) ([]core.Observation, error) {
	copied := make([]core.Observation, len(observations))
	for i, observation := range observations {
		if err := observation.Validate(); err != nil {
			return nil, fmt.Errorf("%w: observation %d: %v", core.ErrInvalidObservation, i, err)
		}
		observation.ObservedAt = observation.ObservedAt.UTC()
		copied[i] = observation
	}
	return copied, nil
}

func sortObservations(values []core.Observation) {
	sort.Slice(values, func(i, j int) bool {
		a, b := values[i], values[j]
		if !a.ObservedAt.Equal(b.ObservedAt) {
			return a.ObservedAt.Before(b.ObservedAt)
		}
		if a.Destination != b.Destination {
			return a.Destination < b.Destination
		}
		if a.Protocol != b.Protocol {
			return a.Protocol < b.Protocol
		}
		if a.Bytes != b.Bytes {
			return a.Bytes < b.Bytes
		}
		return a.Connections < b.Connections
	})
}
