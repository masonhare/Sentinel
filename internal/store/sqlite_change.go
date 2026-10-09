package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
	"project-sentinel/internal/core"
)

// SQLiteChangeStore owns a database connection pool for behavioral changes and triage status.
// Call Close when finished.
type SQLiteChangeStore struct {
	db *sql.DB
	mu sync.Mutex
}

var _ core.ChangeStore = (*SQLiteChangeStore)(nil)

// OpenSQLiteChangeStore opens a SQLite database and initializes the behavioral_changes table.
func OpenSQLiteChangeStore(ctx context.Context, path string) (*SQLiteChangeStore, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("change database path is required")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open change database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err = db.ExecContext(ctx, `PRAGMA busy_timeout = 5000`); err == nil {
		_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS behavioral_changes (
			id TEXT PRIMARY KEY NOT NULL,
			device_id TEXT NOT NULL,
			summary TEXT NOT NULL,
			risk TEXT NOT NULL,
			status TEXT NOT NULL,
			created_at_unix_nano INTEGER NOT NULL,
			updated_at_unix_nano INTEGER NOT NULL,
			evidence_json TEXT NOT NULL
		)`)
	}
	if err == nil {
		_, err = db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS behavioral_changes_created_idx
			ON behavioral_changes(created_at_unix_nano, id)`)
	}
	if err == nil {
		_, err = db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS behavioral_changes_device_idx
			ON behavioral_changes(device_id)`)
	}
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize change database: %w", err)
	}
	return &SQLiteChangeStore{db: db}, nil
}

// Close closes the underlying SQLite connection pool.
func (s *SQLiteChangeStore) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Save validates and upserts a behavioral change by ID.
// Replayed detections preserve an existing review and its audit timestamps.
func (s *SQLiteChangeStore) Save(ctx context.Context, change core.BehavioralChange) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := change.Validate(); err != nil {
		return fmt.Errorf("%w: %v", core.ErrInvalidChange, err)
	}
	evidenceJSON, err := json.Marshal(change.Evidence)
	if err != nil {
		return fmt.Errorf("encode evidence: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO behavioral_changes (
			id, device_id, summary, risk, status, created_at_unix_nano, updated_at_unix_nano, evidence_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			device_id = excluded.device_id,
			summary = excluded.summary,
			risk = excluded.risk,
			status = CASE WHEN excluded.status = 'detected' AND behavioral_changes.status != 'detected'
				THEN behavioral_changes.status ELSE excluded.status END,
			created_at_unix_nano = CASE WHEN excluded.status = 'detected' AND behavioral_changes.status != 'detected'
				THEN behavioral_changes.created_at_unix_nano ELSE excluded.created_at_unix_nano END,
			updated_at_unix_nano = CASE WHEN excluded.status = 'detected' AND behavioral_changes.status != 'detected'
				THEN behavioral_changes.updated_at_unix_nano ELSE excluded.updated_at_unix_nano END,
			evidence_json = excluded.evidence_json
	`, change.ID, change.DeviceID, change.Summary, string(change.Risk), string(change.Status),
		change.CreatedAt.UTC().UnixNano(), change.UpdatedAt.UTC().UnixNano(), string(evidenceJSON))
	if err != nil {
		return fmt.Errorf("save behavioral change: %w", err)
	}
	return nil
}

// Get returns a behavioral change by ID with an independent evidence copy.
func (s *SQLiteChangeStore) Get(ctx context.Context, id string) (core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return core.BehavioralChange{}, err
	}
	if strings.TrimSpace(id) == "" {
		return core.BehavioralChange{}, core.ErrInvalidChangeID
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var (
		c             core.BehavioralChange
		riskStr       string
		statusStr     string
		createdAtNano int64
		updatedAtNano int64
		evidenceStr   string
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT id, device_id, summary, risk, status, created_at_unix_nano, updated_at_unix_nano, evidence_json
		FROM behavioral_changes WHERE id = ?
	`, id).Scan(&c.ID, &c.DeviceID, &c.Summary, &riskStr, &statusStr, &createdAtNano, &updatedAtNano, &evidenceStr)
	if errors.Is(err, sql.ErrNoRows) {
		return core.BehavioralChange{}, fmt.Errorf("%w: %q", core.ErrChangeNotFound, id)
	}
	if err != nil {
		return core.BehavioralChange{}, fmt.Errorf("read behavioral change: %w", err)
	}
	c.Risk = core.RiskLevel(riskStr)
	c.Status = core.ChangeStatus(statusStr)
	c.CreatedAt = time.Unix(0, createdAtNano).UTC()
	c.UpdatedAt = time.Unix(0, updatedAtNano).UTC()
	if err := json.Unmarshal([]byte(evidenceStr), &c.Evidence); err != nil {
		return core.BehavioralChange{}, fmt.Errorf("decode stored evidence: %w", err)
	}
	for i := range c.Evidence {
		c.Evidence[i].ObservedAt = c.Evidence[i].ObservedAt.UTC()
	}
	if err := c.Validate(); err != nil {
		return core.BehavioralChange{}, fmt.Errorf("invalid stored change: %w", err)
	}
	return c, nil
}

// List returns all behavioral changes ordered by creation time, earliest first,
// then by ID in ascending order when creation times are equal.
// Each returned change has an independent evidence copy.
func (s *SQLiteChangeStore) List(ctx context.Context) ([]core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, device_id, summary, risk, status, created_at_unix_nano, updated_at_unix_nano, evidence_json
		FROM behavioral_changes
		ORDER BY created_at_unix_nano ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("query behavioral changes: %w", err)
	}
	defer rows.Close()

	result := make([]core.BehavioralChange, 0)
	for rows.Next() {
		var (
			c             core.BehavioralChange
			riskStr       string
			statusStr     string
			createdAtNano int64
			updatedAtNano int64
			evidenceStr   string
		)
		if err := rows.Scan(&c.ID, &c.DeviceID, &c.Summary, &riskStr, &statusStr, &createdAtNano, &updatedAtNano, &evidenceStr); err != nil {
			return nil, fmt.Errorf("scan behavioral change: %w", err)
		}
		c.Risk = core.RiskLevel(riskStr)
		c.Status = core.ChangeStatus(statusStr)
		c.CreatedAt = time.Unix(0, createdAtNano).UTC()
		c.UpdatedAt = time.Unix(0, updatedAtNano).UTC()
		if err := json.Unmarshal([]byte(evidenceStr), &c.Evidence); err != nil {
			return nil, fmt.Errorf("decode stored evidence: %w", err)
		}
		for i := range c.Evidence {
			c.Evidence[i].ObservedAt = c.Evidence[i].ObservedAt.UTC()
		}
		if err := c.Validate(); err != nil {
			return nil, fmt.Errorf("invalid stored change: %w", err)
		}
		result = append(result, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read behavioral changes: %w", err)
	}
	return result, nil
}

// UpdateStatus atomically updates only status and audit time, preserving evidence.
// Any review status can move to another review status; detected is creation-only.
// Repeating the same status is an idempotent no-op. now is explicit for repeatable tests.
func (s *SQLiteChangeStore) UpdateStatus(ctx context.Context, id string, status core.ChangeStatus, now time.Time) (core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return core.BehavioralChange{}, err
	}
	if status != core.StatusReviewing && status != core.StatusExplained && status != core.StatusDismissed {
		return core.BehavioralChange{}, core.ErrInvalidReviewStatus
	}
	if now.IsZero() {
		return core.BehavioralChange{}, errors.New("review update time is required")
	}
	if strings.TrimSpace(id) == "" {
		return core.BehavioralChange{}, core.ErrInvalidChangeID
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var (
		c             core.BehavioralChange
		riskStr       string
		statusStr     string
		createdAtNano int64
		updatedAtNano int64
		evidenceStr   string
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT id, device_id, summary, risk, status, created_at_unix_nano, updated_at_unix_nano, evidence_json
		FROM behavioral_changes WHERE id = ?
	`, id).Scan(&c.ID, &c.DeviceID, &c.Summary, &riskStr, &statusStr, &createdAtNano, &updatedAtNano, &evidenceStr)
	if errors.Is(err, sql.ErrNoRows) {
		return core.BehavioralChange{}, fmt.Errorf("%w: %q", core.ErrChangeNotFound, id)
	}
	if err != nil {
		return core.BehavioralChange{}, fmt.Errorf("read change for update: %w", err)
	}
	c.Risk = core.RiskLevel(riskStr)
	c.Status = core.ChangeStatus(statusStr)
	c.CreatedAt = time.Unix(0, createdAtNano).UTC()
	c.UpdatedAt = time.Unix(0, updatedAtNano).UTC()
	if err := json.Unmarshal([]byte(evidenceStr), &c.Evidence); err != nil {
		return core.BehavioralChange{}, fmt.Errorf("decode stored evidence: %w", err)
	}
	for i := range c.Evidence {
		c.Evidence[i].ObservedAt = c.Evidence[i].ObservedAt.UTC()
	}

	if c.Status == status {
		return c, nil
	}

	newUpdatedAt := now.UTC()
	if !newUpdatedAt.After(c.UpdatedAt) {
		newUpdatedAt = c.UpdatedAt.Add(time.Nanosecond).UTC()
	}

	_, err = s.db.ExecContext(ctx, `
		UPDATE behavioral_changes
		SET status = ?, updated_at_unix_nano = ?
		WHERE id = ?
	`, string(status), newUpdatedAt.UnixNano(), id)
	if err != nil {
		return core.BehavioralChange{}, fmt.Errorf("update change status: %w", err)
	}

	c.Status = status
	c.UpdatedAt = newUpdatedAt
	return c, nil
}
