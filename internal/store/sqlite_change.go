package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"project-sentinel/internal/cleanup"
	"strings"
	"sync"
	"time"

	"project-sentinel/internal/core"
)

// SQLiteChangeStore persists behavioral changes to SQLite with atomic review updates.
type SQLiteChangeStore struct {
	path      string
	db        *sql.DB
	stmtCache *StatementCache
	mu        sync.Mutex
}

var _ core.ChangeStore = (*SQLiteChangeStore)(nil)

const (
	saveChangeSQL = `
		INSERT INTO behavioral_changes (
			id, device_id, summary, risk, status, created_at_unix_nano, updated_at_unix_nano, evidence_json, notes, reviewed_by, notes_updated_at_unix_nano, notification_status, notified_at_unix_nano, notification_error
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			device_id = excluded.device_id,
			summary = excluded.summary,
			risk = excluded.risk,
			status = CASE WHEN excluded.status = 'detected' AND (behavioral_changes.status != 'detected' OR behavioral_changes.notes_updated_at_unix_nano != 0)
				THEN behavioral_changes.status ELSE excluded.status END,
			created_at_unix_nano = CASE WHEN excluded.status = 'detected' AND (behavioral_changes.status != 'detected' OR behavioral_changes.notes_updated_at_unix_nano != 0)
				THEN behavioral_changes.created_at_unix_nano ELSE excluded.created_at_unix_nano END,
			updated_at_unix_nano = CASE WHEN excluded.status = 'detected' AND (behavioral_changes.status != 'detected' OR behavioral_changes.notes_updated_at_unix_nano != 0)
				THEN behavioral_changes.updated_at_unix_nano ELSE excluded.updated_at_unix_nano END,
			evidence_json = excluded.evidence_json,
			notification_status = CASE WHEN excluded.notification_status != '' AND excluded.notification_status != 'none'
				THEN excluded.notification_status ELSE behavioral_changes.notification_status END,
			notified_at_unix_nano = CASE WHEN excluded.notified_at_unix_nano != 0
				THEN excluded.notified_at_unix_nano ELSE behavioral_changes.notified_at_unix_nano END,
			notification_error = CASE WHEN excluded.notification_error != ''
				THEN excluded.notification_error ELSE behavioral_changes.notification_error END
	`

	getChangeSQLStr = `
		SELECT id, device_id, summary, risk, status, created_at_unix_nano, updated_at_unix_nano, evidence_json, notes, reviewed_by, notes_updated_at_unix_nano, notification_status, notified_at_unix_nano, notification_error
		FROM behavioral_changes WHERE id = ?
	`

	listChangesSQLStr = `
		SELECT id, device_id, summary, risk, status, created_at_unix_nano, updated_at_unix_nano, evidence_json, notes, reviewed_by, notes_updated_at_unix_nano, notification_status, notified_at_unix_nano, notification_error
		FROM behavioral_changes
		ORDER BY created_at_unix_nano ASC, id ASC
	`
)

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
	if err = ConfigureOptimizedSQLite(ctx, db, path); err == nil {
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
		err = migrateChangeAnnotations(ctx, db)
	}
	if err == nil {
		err = migrateChangeNotifications(ctx, db)
	}
	if err == nil {
		_, err = db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS behavioral_changes_created_idx
			ON behavioral_changes(created_at_unix_nano, id)`)
	}
	if err == nil {
		_, err = db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS behavioral_changes_device_idx
			ON behavioral_changes(device_id)`)
	}
	if err == nil {
		// Targeted composite index for finding queries by status, risk, and creation time
		_, err = db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_changes_status_risk
			ON behavioral_changes(status, risk, created_at_unix_nano)`)
	}
	if err == nil {
		_, err = db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_changes_risk_status
			ON behavioral_changes(risk, status, created_at_unix_nano)`)
	}
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize change database: %w", err)
	}
	return &SQLiteChangeStore{
		db:        db,
		path:      path,
		stmtCache: NewStatementCache(db),
	}, nil
}

// Close closes the underlying SQLite connection pool and cached statements.
func (s *SQLiteChangeStore) Close() error {
	if s.db == nil {
		return nil
	}
	if s.stmtCache != nil {
		_ = s.stmtCache.Close()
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
	evidenceJSON, err := encodeFindingEvidence(change)
	if err != nil {
		return fmt.Errorf("encode evidence: %w", err)
	}

	notifStatus := string(change.NotificationStatus)
	if notifStatus == "" {
		notifStatus = string(core.NotificationNone)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	args := []any{
		change.ID, change.DeviceID, change.Summary, string(change.Risk), string(change.Status),
		change.CreatedAt.UTC().UnixNano(), change.UpdatedAt.UTC().UnixNano(), string(evidenceJSON),
		change.Notes, change.ReviewedBy, annotationNano(change.NotesUpdatedAt),
		notifStatus, annotationNano(change.NotifiedAt), change.NotificationError,
	}

	if s.stmtCache != nil {
		_, err = s.stmtCache.ExecContext(ctx, saveChangeSQL, args...)
	} else {
		_, err = s.db.ExecContext(ctx, saveChangeSQL, args...)
	}
	if err != nil {
		return fmt.Errorf("save behavioral change: %w", err)
	}
	return nil
}

// Get returns a behavioral change by ID with an independent evidence copy.
func (s *SQLiteChangeStore) Get(ctx context.Context, id string) (core.BehavioralChange, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reader := sqlReader(s.db)
	if s.stmtCache != nil {
		reader = s.stmtCache
	}
	return getChangeSQL(ctx, reader, id)
}

func getChangeSQL(ctx context.Context, q sqlReader, id string) (core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return core.BehavioralChange{}, err
	}
	if strings.TrimSpace(id) == "" {
		return core.BehavioralChange{}, core.ErrInvalidChangeID
	}

	var (
		c             core.BehavioralChange
		riskStr       string
		statusStr     string
		createdAtNano int64
		updatedAtNano int64
		evidenceStr   string
		notesNano     int64
		notifStatus   string
		notifiedNano  int64
		notifErr      string
	)
	err := q.QueryRowContext(ctx, getChangeSQLStr, id).Scan(&c.ID, &c.DeviceID, &c.Summary, &riskStr, &statusStr, &createdAtNano, &updatedAtNano, &evidenceStr, &c.Notes, &c.ReviewedBy, &notesNano, &notifStatus, &notifiedNano, &notifErr)
	if errors.Is(err, sql.ErrNoRows) {
		return core.BehavioralChange{}, fmt.Errorf("%w: %q", core.ErrChangeNotFound, id)
	}
	if err != nil {
		return core.BehavioralChange{}, fmt.Errorf("read behavioral change: %w", err)
	}
	if notesNano != 0 {
		c.NotesUpdatedAt = time.Unix(0, notesNano).UTC()
	}
	if notifiedNano != 0 {
		c.NotifiedAt = time.Unix(0, notifiedNano).UTC()
	}
	c.NotificationStatus = core.NotificationStatus(notifStatus)
	if c.NotificationStatus == "" {
		c.NotificationStatus = core.NotificationNone
	}
	c.NotificationError = notifErr
	c.Risk = core.RiskLevel(riskStr)
	c.Status = core.ChangeStatus(statusStr)
	c.CreatedAt = time.Unix(0, createdAtNano).UTC()
	c.UpdatedAt = time.Unix(0, updatedAtNano).UTC()
	if err := decodeFindingEvidence(evidenceStr, &c); err != nil {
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
	s.mu.Lock()
	defer s.mu.Unlock()
	reader := sqlReader(s.db)
	if s.stmtCache != nil {
		reader = s.stmtCache
	}
	return listChangesSQL(ctx, reader)
}

func listChangesSQL(ctx context.Context, q sqlReader) ([]core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	rows, err := q.QueryContext(ctx, listChangesSQLStr)
	if err != nil {
		return nil, fmt.Errorf("query behavioral changes: %w", err)
	}
	defer cleanup.Close(rows)

	result := make([]core.BehavioralChange, 0)
	for rows.Next() {
		var (
			c             core.BehavioralChange
			riskStr       string
			statusStr     string
			createdAtNano int64
			updatedAtNano int64
			evidenceStr   string
			notesNano     int64
			notifStatus   string
			notifiedNano  int64
			notifErr      string
		)
		if err := rows.Scan(&c.ID, &c.DeviceID, &c.Summary, &riskStr, &statusStr, &createdAtNano, &updatedAtNano, &evidenceStr, &c.Notes, &c.ReviewedBy, &notesNano, &notifStatus, &notifiedNano, &notifErr); err != nil {
			return nil, fmt.Errorf("scan behavioral change: %w", err)
		}
		if notesNano != 0 {
			c.NotesUpdatedAt = time.Unix(0, notesNano).UTC()
		}
		if notifiedNano != 0 {
			c.NotifiedAt = time.Unix(0, notifiedNano).UTC()
		}
		c.NotificationStatus = core.NotificationStatus(notifStatus)
		if c.NotificationStatus == "" {
			c.NotificationStatus = core.NotificationNone
		}
		c.NotificationError = notifErr
		c.Risk = core.RiskLevel(riskStr)
		c.Status = core.ChangeStatus(statusStr)
		c.CreatedAt = time.Unix(0, createdAtNano).UTC()
		c.UpdatedAt = time.Unix(0, updatedAtNano).UTC()
		if err := decodeFindingEvidence(evidenceStr, &c); err != nil {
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
	return s.UpdateReview(ctx, id, core.ReviewUpdate{Status: &status}, now)
}

const updateReviewSQL = `
 UPDATE behavioral_changes SET
 status = COALESCE(?1, status), notes = COALESCE(?2, notes), reviewed_by = COALESCE(?3, reviewed_by),
 notes_updated_at_unix_nano = CASE WHEN
 (?2 IS NOT NULL AND ?2 != notes) OR (?3 IS NOT NULL AND ?3 != reviewed_by)
 THEN MAX(?4, updated_at_unix_nano + 1) ELSE notes_updated_at_unix_nano END,
 updated_at_unix_nano = CASE WHEN
 (?1 IS NOT NULL AND ?1 != status) OR (?2 IS NOT NULL AND ?2 != notes) OR (?3 IS NOT NULL AND ?3 != reviewed_by)
 THEN MAX(?4, updated_at_unix_nano + 1) ELSE updated_at_unix_nano END
 WHERE id = ?5
 RETURNING id, device_id, summary, risk, status, created_at_unix_nano, updated_at_unix_nano, evidence_json, notes, reviewed_by, notes_updated_at_unix_nano, notification_status, notified_at_unix_nano, notification_error
`

// UpdateReview merges the supplied review fields into a stored finding.
// One UPDATE RETURNING statement merges fields and returns its own atomic result,
// including when another SQLite connection edits the same finding.
func (s *SQLiteChangeStore) UpdateReview(ctx context.Context, id string, update core.ReviewUpdate, now time.Time) (core.BehavioralChange, error) {
	if err := validateReview(ctx, id, update, now); err != nil {
		return core.BehavioralChange{}, err
	}
	var status, notes, reviewer any
	if update.Status != nil {
		status = string(*update.Status)
	}
	if update.Notes != nil {
		notes = *update.Notes
	}
	if update.ReviewedBy != nil {
		reviewer = *update.ReviewedBy
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var row *sql.Row
	if s.stmtCache != nil {
		row = s.stmtCache.QueryRowContext(ctx, updateReviewSQL, status, notes, reviewer, now.UTC().UnixNano(), id)
	} else {
		row = s.db.QueryRowContext(ctx, updateReviewSQL, status, notes, reviewer, now.UTC().UnixNano(), id)
	}

	var c core.BehavioralChange
	var created, updated, annotated, notified int64
	var notifStatus, notifErr, evidence string
	err := row.Scan(&c.ID, &c.DeviceID, &c.Summary, &c.Risk, &c.Status, &created, &updated, &evidence, &c.Notes, &c.ReviewedBy, &annotated, &notifStatus, &notified, &notifErr)
	if errors.Is(err, sql.ErrNoRows) {
		return c, core.ErrChangeNotFound
	}
	if err != nil {
		return c, fmt.Errorf("update review: %w", err)
	}
	c.CreatedAt, c.UpdatedAt = time.Unix(0, created).UTC(), time.Unix(0, updated).UTC()
	if annotated != 0 {
		c.NotesUpdatedAt = time.Unix(0, annotated).UTC()
	}
	if notified != 0 {
		c.NotifiedAt = time.Unix(0, notified).UTC()
	}
	c.NotificationStatus = core.NotificationStatus(notifStatus)
	if c.NotificationStatus == "" {
		c.NotificationStatus = core.NotificationNone
	}
	c.NotificationError = notifErr
	if err := decodeFindingEvidence(evidence, &c); err != nil {
		return c, err
	}
	for i := range c.Evidence {
		c.Evidence[i].ObservedAt = c.Evidence[i].ObservedAt.UTC()
	}
	return c, c.Validate()
}

const updateNotificationSQL = `
	UPDATE behavioral_changes SET
		notification_status = ?1,
		notified_at_unix_nano = ?2,
		notification_error = ?3
	WHERE id = ?4
	RETURNING id, device_id, summary, risk, status, created_at_unix_nano, updated_at_unix_nano, evidence_json, notes, reviewed_by, notes_updated_at_unix_nano, notification_status, notified_at_unix_nano, notification_error
`

// UpdateNotification atomically updates the notification lifecycle fields for a finding.
func (s *SQLiteChangeStore) UpdateNotification(ctx context.Context, id string, status core.NotificationStatus, at time.Time, errDetail string) (core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return core.BehavioralChange{}, err
	}
	if strings.TrimSpace(id) == "" {
		return core.BehavioralChange{}, core.ErrInvalidChangeID
	}
	if !status.Valid() || status == "" {
		return core.BehavioralChange{}, errors.New("invalid notification status")
	}
	var stamp time.Time
	if at.IsZero() {
		stamp = time.Now().UTC()
	} else {
		stamp = at.UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var row *sql.Row
	if s.stmtCache != nil {
		row = s.stmtCache.QueryRowContext(ctx, updateNotificationSQL, string(status), stamp.UnixNano(), errDetail, id)
	} else {
		row = s.db.QueryRowContext(ctx, updateNotificationSQL, string(status), stamp.UnixNano(), errDetail, id)
	}

	var (
		c             core.BehavioralChange
		riskStr       string
		statusStr     string
		createdAtNano int64
		updatedAtNano int64
		evidenceStr   string
		notesNano     int64
		notifStatus   string
		notifiedNano  int64
		notifErr      string
	)
	err := row.Scan(&c.ID, &c.DeviceID, &c.Summary, &riskStr, &statusStr, &createdAtNano, &updatedAtNano, &evidenceStr, &c.Notes, &c.ReviewedBy, &notesNano, &notifStatus, &notifiedNano, &notifErr)
	if errors.Is(err, sql.ErrNoRows) {
		return c, fmt.Errorf("%w: %q", core.ErrChangeNotFound, id)
	}
	if err != nil {
		return c, fmt.Errorf("update notification: %w", err)
	}
	if notesNano != 0 {
		c.NotesUpdatedAt = time.Unix(0, notesNano).UTC()
	}
	if notifiedNano != 0 {
		c.NotifiedAt = time.Unix(0, notifiedNano).UTC()
	}
	c.NotificationStatus = core.NotificationStatus(notifStatus)
	if c.NotificationStatus == "" {
		c.NotificationStatus = core.NotificationNone
	}
	c.NotificationError = notifErr
	c.Risk = core.RiskLevel(riskStr)
	c.Status = core.ChangeStatus(statusStr)
	c.CreatedAt = time.Unix(0, createdAtNano).UTC()
	c.UpdatedAt = time.Unix(0, updatedAtNano).UTC()
	if err := decodeFindingEvidence(evidenceStr, &c); err != nil {
		return c, err
	}
	for i := range c.Evidence {
		c.Evidence[i].ObservedAt = c.Evidence[i].ObservedAt.UTC()
	}
	return c, c.Validate()
}

func annotationNano(stamp time.Time) int64 {
	if stamp.IsZero() {
		return 0
	}
	return stamp.UTC().UnixNano()
}

// Existing databases gain nullable-free annotation columns without rewriting rows.
func migrateChangeAnnotations(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer cleanup.Rollback(tx)
	rows, err := tx.QueryContext(ctx, "PRAGMA table_info(behavioral_changes)")
	if err != nil {
		return err
	}
	columns := map[string]bool{}
	for rows.Next() {
		var cid, notnull, pk int
		var name, kind string
		var fallback any
		if err := rows.Scan(&cid, &name, &kind, &notnull, &fallback, &pk); err != nil {
			cleanup.Close(rows)
			return err
		}
		columns[name] = true
	}
	err = rows.Err()
	cleanup.Close(rows)
	if err != nil {
		return err
	}
	for _, col := range []struct{ name, definition string }{
		{"notes", "TEXT NOT NULL DEFAULT ''"},
		{"reviewed_by", "TEXT NOT NULL DEFAULT ''"},
		{"notes_updated_at_unix_nano", "INTEGER NOT NULL DEFAULT 0"},
	} {
		if !columns[col.name] {
			if _, err := tx.ExecContext(ctx, "ALTER TABLE behavioral_changes ADD COLUMN "+col.name+" "+col.definition); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// Existing databases gain nullable-free notification audit columns without rewriting rows.
func migrateChangeNotifications(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer cleanup.Rollback(tx)
	rows, err := tx.QueryContext(ctx, "PRAGMA table_info(behavioral_changes)")
	if err != nil {
		return err
	}
	columns := map[string]bool{}
	for rows.Next() {
		var cid, notnull, pk int
		var name, kind string
		var fallback any
		if err := rows.Scan(&cid, &name, &kind, &notnull, &fallback, &pk); err != nil {
			cleanup.Close(rows)
			return err
		}
		columns[name] = true
	}
	err = rows.Err()
	cleanup.Close(rows)
	if err != nil {
		return err
	}
	for _, col := range []struct{ name, definition string }{
		{"notification_status", "TEXT NOT NULL DEFAULT 'none'"},
		{"notified_at_unix_nano", "INTEGER NOT NULL DEFAULT 0"},
		{"notification_error", "TEXT NOT NULL DEFAULT ''"},
	} {
		if !columns[col.name] {
			if _, err := tx.ExecContext(ctx, "ALTER TABLE behavioral_changes ADD COLUMN "+col.name+" "+col.definition); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// SnapshotSource identifies the database used for consistent audit snapshots.
func (s *SQLiteChangeStore) SnapshotSource() string { return s.path }
