package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"project-sentinel/internal/cleanup"
	"strings"

	_ "modernc.org/sqlite"
	"project-sentinel/internal/core"
)

// SQLiteBaselineStore owns a database connection pool. Call Close when finished.
// It stores only current baselines; observation storage is a separate component.
type SQLiteBaselineStore struct {
	db        *sql.DB
	path      string
	stmtCache *StatementCache
}

var _ core.BaselineStore = (*SQLiteBaselineStore)(nil)

const (
	saveBaselineSQL = `INSERT INTO baseline_snapshots(device_id, format_version, snapshot_json)
		VALUES (?, 1, ?) ON CONFLICT(device_id) DO UPDATE SET
		format_version = excluded.format_version, snapshot_json = excluded.snapshot_json`

	getBaselineSQLStr = `SELECT format_version, snapshot_json FROM baseline_snapshots WHERE device_id = ?`
)

// OpenSQLiteBaselineStore opens a file (or :memory:) and creates the baseline
// table if absent. The parent directory must exist. Other tables are untouched.
func OpenSQLiteBaselineStore(ctx context.Context, path string) (*SQLiteBaselineStore, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("baseline database path is required")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open baseline database: %w", err)
	}
	if err = ConfigureOptimizedSQLite(ctx, db, path); err == nil {
		_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS baseline_snapshots (
			device_id TEXT PRIMARY KEY NOT NULL,
			format_version INTEGER NOT NULL CHECK (format_version = 1),
			snapshot_json TEXT NOT NULL
		)`)
	}
	if err == nil {
		// Targeted index for historical and versioned baseline lookups
		_, err = db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_baselines_device_version
			ON baseline_snapshots(device_id, format_version)`)
	}
	if err != nil {
		cleanup.Close(db)
		return nil, fmt.Errorf("initialize baseline database: %w", err)
	}
	return &SQLiteBaselineStore{
		db:        db,
		path:      path,
		stmtCache: NewStatementCache(db),
	}, nil
}

// Close releases the store's connections and cached statements. Saved snapshots remain on disk.
func (s *SQLiteBaselineStore) Close() error {
	if s.db == nil {
		return nil
	}
	if s.stmtCache != nil {
		_ = s.stmtCache.Close()
	}
	return s.db.Close()
}

// Save validates and atomically replaces the current snapshot for its device.
// JSON serialization gives the stored record independent ownership of slices.
func (s *SQLiteBaselineStore) Save(ctx context.Context, snapshot core.BaselineSnapshot) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := snapshot.Validate(); err != nil {
		return fmt.Errorf("%w: %v", core.ErrInvalidBaseline, err)
	}
	payload, err := json.Marshal(snapshot)
	if err != nil {
		return fmt.Errorf("encode baseline: %w", err)
	}
	if s.stmtCache != nil {
		_, err = s.stmtCache.ExecContext(ctx, saveBaselineSQL, snapshot.DeviceID, string(payload))
	} else {
		_, err = s.db.ExecContext(ctx, saveBaselineSQL, snapshot.DeviceID, string(payload))
	}
	if err != nil {
		return fmt.Errorf("save baseline: %w", err)
	}
	return nil
}

// GetCurrent returns independently decoded data, or a zero snapshot on error.
func (s *SQLiteBaselineStore) GetCurrent(ctx context.Context, deviceID string) (core.BaselineSnapshot, error) {
	reader := sqlReader(s.db)
	if s.stmtCache != nil {
		reader = s.stmtCache
	}
	return getBaselineSQL(ctx, reader, deviceID)
}

func getBaselineSQL(ctx context.Context, q sqlReader, deviceID string) (core.BaselineSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return core.BaselineSnapshot{}, err
	}
	if strings.TrimSpace(deviceID) == "" {
		return core.BaselineSnapshot{}, core.ErrInvalidDeviceID
	}
	var payload string
	var version int
	err := q.QueryRowContext(ctx, getBaselineSQLStr, deviceID).Scan(&version, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return core.BaselineSnapshot{}, fmt.Errorf("%w: %q", core.ErrBaselineNotFound, deviceID)
	}
	if err != nil {
		return core.BaselineSnapshot{}, fmt.Errorf("read baseline: %w", err)
	}
	if version != 1 {
		return core.BaselineSnapshot{}, fmt.Errorf("unsupported baseline format %d", version)
	}
	var snapshot core.BaselineSnapshot
	if err := json.Unmarshal([]byte(payload), &snapshot); err != nil {
		return core.BaselineSnapshot{}, fmt.Errorf("decode stored baseline: %w", err)
	}
	if err := snapshot.Validate(); err != nil {
		return core.BaselineSnapshot{}, fmt.Errorf("invalid stored baseline: %w", err)
	}
	if snapshot.DeviceID != deviceID {
		return core.BaselineSnapshot{}, errors.New("stored baseline device id does not match its key")
	}
	return snapshot, nil
}

// SnapshotSource identifies the database used for consistent audit snapshots.
func (s *SQLiteBaselineStore) SnapshotSource() string { return s.path }
