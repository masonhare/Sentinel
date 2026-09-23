package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
	"project-sentinel/internal/core"
)

// SQLiteObservationStore owns a database connection pool for observation
// history. Call Close when finished.
type SQLiteObservationStore struct{ db *sql.DB }

var _ core.ObservationStore = (*SQLiteObservationStore)(nil)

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
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err = db.ExecContext(ctx, `PRAGMA busy_timeout = 5000`); err == nil {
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
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("initialize observation database: %w", err)
	}
	return &SQLiteObservationStore{db: db}, nil
}

// Close releases the store's connections. Saved observations remain on disk.
func (s *SQLiteObservationStore) Close() error { return s.db.Close() }

// SaveObservations validates and appends the batch in one transaction.
func (s *SQLiteObservationStore) SaveObservations(ctx context.Context, observations []core.Observation) error {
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
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin observation save: %w", err)
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO observations(
		device_id, destination, protocol, bytes, connections, observed_at_unix_nano
	) VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare observation save: %w", err)
	}
	defer stmt.Close()
	for _, observation := range copied {
		_, err = stmt.ExecContext(ctx, observation.DeviceID, observation.Destination, observation.Protocol,
			observation.Bytes, observation.Connections, observation.ObservedAt.UnixNano())
		if err != nil {
			return fmt.Errorf("save observation: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit observation save: %w", err)
	}
	return nil
}

// ListObservations returns observations for deviceID in [start, end).
func (s *SQLiteObservationStore) ListObservations(ctx context.Context, deviceID string, start, end time.Time) ([]core.Observation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(deviceID) == "" {
		return nil, core.ErrInvalidDeviceID
	}
	if err := core.ValidateObservationWindow(start, end); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT device_id, destination, protocol, bytes, connections, observed_at_unix_nano
		FROM observations
		WHERE device_id = ? AND observed_at_unix_nano >= ? AND observed_at_unix_nano < ?
		ORDER BY observed_at_unix_nano, destination, protocol, bytes, connections, id`,
		deviceID, start.UTC().UnixNano(), end.UTC().UnixNano())
	if err != nil {
		return nil, fmt.Errorf("query observations: %w", err)
	}
	defer rows.Close()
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
