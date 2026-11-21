package store

import (
	"context"
	"database/sql"
	"os"
	"project-sentinel/internal/health"
)

// StorageDiagnostics returns or contains storage usage and connection statistics.
func (s *SQLiteObservationStore) StorageDiagnostics(ctx context.Context) (health.StorageDiagnostics, error) {
	r := health.StorageDiagnostics{Mode: "sqlite", Rows: map[string]int64{}, VacuumStatus: "incremental_page_reuse"}
	var seq int
	var name, path string
	if err := s.db.QueryRowContext(ctx, "PRAGMA database_list").Scan(&seq, &name, &path); err != nil {
		return r, err
	}
	if path != "" {
		if f, err := os.Stat(path); err == nil {
			r.DatabaseBytes = f.Size()
		}
		if f, err := os.Stat(path + "-wal"); err == nil {
			r.WALBytes = f.Size()
		}
	}
	var freelist int64
	if err := s.db.QueryRowContext(ctx, "PRAGMA freelist_count").Scan(&freelist); err == nil {
		r.FreelistPages = freelist
	}
	for _, table := range []string{"observations", "baseline_snapshots", "behavioral_changes", "live_learning_state", "imported_batches"} {
		var exists int
		if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&exists); err != nil {
			return r, err
		}
		if exists == 0 {
			continue
		}
		var n int64
		if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			return r, err
		}
		r.Rows[table] = n
	}
	stats := s.db.Stats()
	r.OpenConnections = stats.OpenConnections
	r.InUseConnections = stats.InUse
	r.WaitCount = stats.WaitCount
	r.WaitSeconds = stats.WaitDuration.Seconds()
	return r, nil
}

// StorageDiagnostics returns or contains storage usage and connection statistics.
func (s *ObservationMemoryStore) StorageDiagnostics(ctx context.Context) (health.StorageDiagnostics, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return health.StorageDiagnostics{Mode: "memory", VacuumStatus: "in_memory", Rows: map[string]int64{"observations": int64(len(s.observations))}}, ctx.Err()
}

// DatabaseStats returns connection-pool statistics for the backing database.
func (s *SQLiteBaselineStore) DatabaseStats() sql.DBStats { return s.db.Stats() }

// DatabaseStats returns connection-pool statistics for the backing database.
func (s *SQLiteChangeStore) DatabaseStats() sql.DBStats { return s.db.Stats() }

// RowCount returns the number of records in the memory store.
func (s *BaselineMemoryStore) RowCount() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return int64(len(s.snapshots))
}

// RowCount returns the number of records in the memory store.
func (s *ChangeMemoryStore) RowCount() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return int64(len(s.changes))
}
