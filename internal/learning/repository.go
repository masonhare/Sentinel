package learning

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	_ "modernc.org/sqlite"
	"project-sentinel/internal/cleanup"
	"project-sentinel/internal/core"
)

type repository struct{ db *sql.DB }

func openRepository(ctx context.Context, path string) (*repository, error) {
	r := &repository{}
	if path == "" {
		return r, nil
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	r.db = db
	for _, statement := range []string{`PRAGMA busy_timeout=5000`, `PRAGMA journal_mode=WAL`, `CREATE TABLE IF NOT EXISTS live_learning_state (id INTEGER PRIMARY KEY CHECK(id=1), payload TEXT NOT NULL)`} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			cleanup.Close(db)
			return nil, err
		}
	}
	return r, nil
}
func (r *repository) close() error {
	if r.db != nil {
		return r.db.Close()
	}
	return nil
}
func (r *repository) load(ctx context.Context) (State, error) {
	var state State
	if r.db == nil {
		return state, ctx.Err()
	}
	var raw string
	err := r.db.QueryRowContext(ctx, `SELECT payload FROM live_learning_state WHERE id=1`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	err = json.Unmarshal([]byte(raw), &state)
	return state, err
}
func (r *repository) save(ctx context.Context, state State, b *core.BaselineSnapshot, baselines core.BaselineStore) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if r.db == nil {
		if b != nil {
			return baselines.Save(ctx, *b)
		}
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer cleanup.Rollback(tx)
	if b != nil {
		if err := b.Validate(); err != nil {
			return err
		}
		payload, err := json.Marshal(b)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO baseline_snapshots(device_id,format_version,snapshot_json) VALUES (?,1,?) ON CONFLICT(device_id) DO UPDATE SET format_version=1,snapshot_json=excluded.snapshot_json`, b.DeviceID, string(payload)); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO live_learning_state(id,payload) VALUES (1,?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload`, string(raw)); err != nil {
		return err
	}
	return tx.Commit()
}
