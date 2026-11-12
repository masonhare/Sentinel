package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
	"project-sentinel/internal/core"
)

// SQLiteBaselineStore owns a database connection pool. Call Close when finished.
// It stores only current baselines; observation storage is a separate component.
type SQLiteBaselineStore struct {
	db   *sql.DB
	path string
}

var _ core.BaselineStore = (*SQLiteBaselineStore)(nil)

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
	if err = configureSQLite(ctx, db); err == nil {
		_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS baseline_snapshots (
			device_id TEXT PRIMARY KEY NOT NULL,
			format_version INTEGER NOT NULL CHECK (format_version = 1),
			snapshot_json TEXT NOT NULL
		)`)
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("initialize baseline database: %w", err)
	}
	return &SQLiteBaselineStore{db: db, path: path}, nil
}

// Close releases the store's connections. Saved snapshots remain on disk.
func (s *SQLiteBaselineStore) Close() error { return s.db.Close() }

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
	_, err = s.db.ExecContext(ctx, `INSERT INTO baseline_snapshots(device_id, format_version, snapshot_json)
		VALUES (?, 1, ?) ON CONFLICT(device_id) DO UPDATE SET
		format_version = excluded.format_version, snapshot_json = excluded.snapshot_json`, snapshot.DeviceID, string(payload))
	if err != nil {
		return fmt.Errorf("save baseline: %w", err)
	}
	return nil
}

// GetCurrent returns independently decoded data, or a zero snapshot on error.
func (s *SQLiteBaselineStore) GetCurrent(ctx context.Context, deviceID string) (core.BaselineSnapshot, error) {
	return getBaselineSQL(ctx, s.db, deviceID)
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
	err := q.QueryRowContext(ctx, `SELECT format_version, snapshot_json FROM baseline_snapshots WHERE device_id = ?`, deviceID).Scan(&version, &payload)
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

func (s *SQLiteBaselineStore) SnapshotSource() string { return s.path }
