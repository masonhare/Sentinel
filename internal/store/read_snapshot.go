package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"project-sentinel/internal/cleanup"
	"project-sentinel/internal/core"
	"time"
)

type sqlReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type auditReader struct {
	tx         *sql.Tx
	identities map[string]snapshotIdentity
}
type snapshotIdentity struct {
	Name       string   `json:"name"`
	Label      string   `json:"label"`
	MACs       []string `json:"macs"`
	NameSource string   `json:"nameSource"`
}

func (r *auditReader) DeviceIdentity(id string) (string, []string, string) {
	v := r.identities[id]
	if v.Label != "" {
		return v.Label, append([]string(nil), v.MACs...), "manual"
	}
	return v.Name, append([]string(nil), v.MACs...), v.NameSource
}
func (r *auditReader) ListObservations(c context.Context, id string, a, b time.Time) ([]core.Observation, error) {
	return listObservationsSQL(c, r.tx, id, a, b)
}
func (r *auditReader) ListDevices(c context.Context) ([]core.DeviceTraffic, error) {
	return listDevicesSQL(c, r.tx)
}
func (r *auditReader) GetCurrent(c context.Context, id string) (core.BaselineSnapshot, error) {
	return getBaselineSQL(c, r.tx, id)
}
func (r *auditReader) List(c context.Context) ([]core.BehavioralChange, error) {
	return listChangesSQL(c, r.tx)
}
func (r *auditReader) Get(c context.Context, id string) (core.BehavioralChange, error) {
	return getChangeSQL(c, r.tx, id)
}

// WithReadSnapshot runs audit queries against a consistent storage snapshot.
// The WAL read transaction pins all tables to one committed database generation.
// Callback readers must not escape; writes continue through other connections.
func (s *SQLiteObservationStore) WithReadSnapshot(ctx context.Context, fn func(core.AuditReader) error) error {
	// Use a dedicated reader pool: the ingestion pool deliberately has one
	// connection, which must stay available while the report is being rendered.
	db, err := sql.Open("sqlite", s.path)
	if err != nil {
		return err
	}
	defer cleanup.Close(db)
	db.SetMaxOpenConns(1)
	if _, err = db.ExecContext(ctx, "PRAGMA query_only=ON"); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer cleanup.Rollback(tx)
	var exists int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='live_learning_state'").Scan(&exists); err != nil {
		return err
	}
	r := &auditReader{tx: tx, identities: map[string]snapshotIdentity{}}
	if exists > 0 {
		var payload string
		err = tx.QueryRowContext(ctx, "SELECT payload FROM live_learning_state WHERE id=1").Scan(&payload)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if err == nil {
			var state struct {
				Identities map[string]snapshotIdentity `json:"identities"`
			}
			if err = json.Unmarshal([]byte(payload), &state); err != nil {
				return err
			}
			r.identities = state.Identities
		}
	}
	return fn(r)
}
