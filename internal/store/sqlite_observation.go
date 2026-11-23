package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"project-sentinel/internal/cleanup"
	"strings"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"
	"project-sentinel/internal/core"
)

// SQLiteObservationStore owns a database connection pool for observation
// history. Call Close when finished.
type SQLiteObservationStore struct {
	db            *sql.DB
	path          string
	stmtCache     *StatementCache
	diskExhausted atomic.Bool
}

var _ core.ObservationStore = (*SQLiteObservationStore)(nil)

const insertObservationSQL = `INSERT INTO observations (
	device_id, destination, protocol, bytes, connections, observed_at_unix_nano
) VALUES (?, ?, ?, ?, ?, ?)`

// OpenSQLiteObservationStore opens a file (or :memory:) and creates the
// observation table if absent. The parent directory must exist.
func OpenSQLiteObservationStore(ctx context.Context, path string) (*SQLiteObservationStore, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("observation database path is required")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open observation database: %w", err)
	}
	if err = ConfigureOptimizedSQLite(ctx, db, path); err == nil {
		_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS observations (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			device_id TEXT NOT NULL,
			destination TEXT NOT NULL,
			protocol TEXT NOT NULL,
			bytes INTEGER NOT NULL CHECK (bytes >= 0),
			connections INTEGER NOT NULL CHECK (connections >= 0),
			observed_at_unix_nano INTEGER NOT NULL
		)`)
	}
	if err == nil {
		_, err = db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS observations_device_time_idx
			ON observations(device_id, observed_at_unix_nano)`)
	}
	if err == nil {
		_, err = db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS observations_time_idx ON observations(observed_at_unix_nano, id)`)
	}
	if err == nil {
		// Targeted schema indexes for fast aggregation and window lookups
		_, err = db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_obs_device_time
			ON observations(device_id, observed_at_unix_nano)`)
	}
	if err == nil {
		// Composite covering index for protocol aggregation queries
		_, err = db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_obs_device_time_proto
			ON observations(device_id, observed_at_unix_nano, protocol, bytes, connections)`)
	}
	if err == nil {
		// Composite covering index for destination aggregation queries
		_, err = db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_obs_device_time_dest
			ON observations(device_id, observed_at_unix_nano, destination, bytes, connections)`)
	}
	if err == nil {
		_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS imported_batches (fingerprint TEXT PRIMARY KEY)`)
	}
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize observation database: %w", err)
	}
	return &SQLiteObservationStore{
		db:        db,
		path:      path,
		stmtCache: NewStatementCache(db),
	}, nil
}

// Close releases the statement cache and closes the database connection.
func (s *SQLiteObservationStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	if s.stmtCache != nil {
		_ = s.stmtCache.Close()
	}
	return s.db.Close()
}

// IsDiskExhausted reports whether the observation store recently experienced a storage full or read-only error.
func (s *SQLiteObservationStore) IsDiskExhausted() bool {
	if s == nil {
		return false
	}
	return s.diskExhausted.Load()
}

// SaveObservations validates and writes a batch in a single transaction.
func (s *SQLiteObservationStore) SaveObservations(ctx context.Context, observations []core.Observation) error {
	return s.saveBatch(ctx, observations, "")
}

// SaveImportedObservations atomically skips an identical previously imported batch.
func (s *SQLiteObservationStore) SaveImportedObservations(ctx context.Context, observations []core.Observation) error {
	return s.saveBatch(ctx, observations, importFingerprint(observations))
}

func (s *SQLiteObservationStore) saveBatch(ctx context.Context, observations []core.Observation, fingerprint string) error {
	err := s.doSaveBatch(ctx, observations, fingerprint)
	if err != nil {
		if IsStorageExhausted(err) {
			s.diskExhausted.Store(true)
		}
		return err
	}
	s.diskExhausted.Store(false)
	return nil
}

func (s *SQLiteObservationStore) doSaveBatch(ctx context.Context, observations []core.Observation, fingerprint string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for i, observation := range observations {
		if err := observation.Validate(); err != nil {
			return fmt.Errorf("%w: observation %d: %v", core.ErrInvalidObservation, i, err)
		}
	}
	if len(observations) == 0 {
		return nil
	}

	// Prepare statement before starting transaction to avoid deadlocking single-connection pools (e.g. :memory:)
	var cachedStmt *sql.Stmt
	if s.stmtCache != nil {
		cachedStmt, _ = s.stmtCache.Prepare(ctx, insertObservationSQL)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin observation transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if fingerprint != "" {
		result, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO imported_batches (fingerprint) VALUES (?)`, fingerprint)
		if err != nil {
			return err
		}
		added, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if added == 0 {
			return nil
		}
	}

	var stmt *sql.Stmt
	if cachedStmt != nil {
		txStmt := tx.StmtContext(ctx, cachedStmt)
		defer cleanup.Close(txStmt)
		stmt = txStmt
	}
	if stmt == nil {
		directStmt, pErr := tx.PrepareContext(ctx, insertObservationSQL)
		if pErr != nil {
			return fmt.Errorf("prepare observation insert: %w", pErr)
		}
		defer cleanup.Close(directStmt)
		stmt = directStmt
	}

	for _, observation := range observations {
		_, err := stmt.ExecContext(ctx,
			observation.DeviceID,
			observation.Destination,
			observation.Protocol,
			observation.Bytes,
			observation.Connections,
			observation.ObservedAt.UTC().UnixNano(),
		)
		if err != nil {
			return fmt.Errorf("insert observation: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit observation transaction: %w", err)
	}
	return nil
}

// ListObservations queries the [start, end) half-open window for deviceID.
func (s *SQLiteObservationStore) ListObservations(ctx context.Context, deviceID string, start, end time.Time) ([]core.Observation, error) {
	reader := sqlReader(s.db)
	if s.stmtCache != nil {
		reader = s.stmtCache
	}
	return listObservationsSQL(ctx, reader, deviceID, start, end)
}

func listObservationsSQL(ctx context.Context, q sqlReader, deviceID string, start, end time.Time) ([]core.Observation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(deviceID) == "" {
		return nil, core.ErrInvalidDeviceID
	}
	if err := core.ValidateObservationWindow(start, end); err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `
		SELECT device_id, destination, protocol, bytes, connections, observed_at_unix_nano
		FROM observations
		WHERE device_id = ? AND observed_at_unix_nano >= ? AND observed_at_unix_nano < ?
		ORDER BY observed_at_unix_nano, destination, protocol, bytes, connections, id`,
		deviceID, start.UTC().UnixNano(), end.UTC().UnixNano())
	if err != nil {
		return nil, fmt.Errorf("query observations: %w", err)
	}
	defer cleanup.Close(rows)
	var result []core.Observation
	for rows.Next() {
		var observation core.Observation
		var observedAt int64
		if err := rows.Scan(&observation.DeviceID, &observation.Destination, &observation.Protocol,
			&observation.Bytes, &observation.Connections, &observedAt); err != nil {
			return nil, fmt.Errorf("scan observation: %w", err)
		}
		observation.ObservedAt = time.Unix(0, observedAt).UTC()
		if err := observation.Validate(); err != nil {
			return nil, fmt.Errorf("invalid stored observation: %w", err)
		}
		result = append(result, observation)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read observations: %w", err)
	}
	return result, nil
}

// ListDevices returns aggregate traffic totals for all known devices,
// ordered by DeviceID ascending.
func (s *SQLiteObservationStore) ListDevices(ctx context.Context) ([]core.DeviceTraffic, error) {
	reader := sqlReader(s.db)
	if s.stmtCache != nil {
		reader = s.stmtCache
	}
	return listDevicesSQL(ctx, reader)
}

func listDevicesSQL(ctx context.Context, q sqlReader) ([]core.DeviceTraffic, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `
		SELECT device_id, MAX(observed_at_unix_nano), SUM(bytes), SUM(connections)
		FROM observations
		GROUP BY device_id
		ORDER BY device_id ASC`)
	if err != nil {
		return nil, fmt.Errorf("query devices: %w", err)
	}
	defer cleanup.Close(rows)

	result := make([]core.DeviceTraffic, 0)
	for rows.Next() {
		var deviceID string
		var lastSeenNano int64
		var totalBytes int64
		var totalConnections int
		if err := rows.Scan(&deviceID, &lastSeenNano, &totalBytes, &totalConnections); err != nil {
			return nil, fmt.Errorf("scan device: %w", err)
		}
		result = append(result, core.DeviceTraffic{
			DeviceID:         deviceID,
			LastSeen:         time.Unix(0, lastSeenNano).UTC(),
			TotalBytes:       totalBytes,
			TotalConnections: totalConnections,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read devices: %w", err)
	}
	return result, nil
}

// SnapshotSource identifies the database used for consistent audit snapshots.
func (s *SQLiteObservationStore) SnapshotSource() string { return s.path }
