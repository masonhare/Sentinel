package store

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"project-sentinel/internal/core"
	"sort"
)

// Fingerprints include timestamps and multiplicity; ordering and time zones do not matter.
func importFingerprint(observations []core.Observation) string {
	copied := append([]core.Observation(nil), observations...)
	for i := range copied {
		copied[i].ObservedAt = copied[i].ObservedAt.UTC()
	}
	sortObservations(copied)
	sort.SliceStable(copied, func(i, j int) bool { return copied[i].DeviceID < copied[j].DeviceID })
	data, _ := json.Marshal(copied)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// SaveImportedObservations stores an import batch without replaying a prior batch.
func (s *ObservationMemoryStore) SaveImportedObservations(ctx context.Context, observations []core.Observation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	copied, err := validateAndCopyObservations(observations)
	if err != nil {
		return err
	}
	key := importFingerprint(copied)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.imports == nil {
		s.imports = make(map[string]bool)
	}
	if s.imports[key] {
		return nil
	}
	s.observations = append(s.observations, copied...)
	s.imports[key] = true
	return nil
}
