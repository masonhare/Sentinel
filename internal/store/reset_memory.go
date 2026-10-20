package store

import "project-sentinel/internal/core"

// ClearMemoryNetwork is called only while the app has paused ingestion/analysis
// and learning mutations. Validate all stores before modifying any of them.
func ClearMemoryNetwork(o core.ObservationStore, b core.BaselineStore, c core.ChangeStore) bool {
	observations, okO := o.(*ObservationMemoryStore)
	baselines, okB := b.(*BaselineMemoryStore)
	changes, okC := c.(*ChangeMemoryStore)
	if !okO || !okB || !okC {
		return false
	}
	observations.mu.Lock()
	baselines.mu.Lock()
	changes.mu.Lock()
	defer observations.mu.Unlock()
	defer baselines.mu.Unlock()
	defer changes.mu.Unlock()
	observations.observations = nil
	observations.imports = map[string]bool{}
	baselines.snapshots = map[string]core.BaselineSnapshot{}
	changes.changes = map[string]core.BehavioralChange{}
	return true
}
