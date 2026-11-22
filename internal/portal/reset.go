package portal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"project-sentinel/internal/cleanup"
	"time"
)

func (s *Store) resetSchema() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS portal_network_resets(workspace TEXT PRIMARY KEY,id TEXT NOT NULL,before_reset TEXT NOT NULL,after_reset TEXT NOT NULL DEFAULT '',expires INTEGER NOT NULL)`)
	return err
}

func (s *Server) queueNetworkReset(ctx context.Context, ws string, c Control) error {
	if err := s.Store.resetSchema(); err != nil {
		return err
	}
	_, err := s.Store.db.ExecContext(ctx, `INSERT INTO portal_network_resets(workspace,id,before_reset,expires) VALUES(?,?,?,?)`, ws, c.ID, c.Reset, c.Expires.UnixNano())
	if err != nil {
		return errors.New("a network reset is awaiting collector acknowledgement; keep the collector connected and refresh before retrying")
	}
	return nil
}

// Called under evidenceMu by syncCollector. The durable transition journal makes
// clearing two databases recoverable: retries finish the same reset, and no old
// generation is accepted once the source's new cutoff has been verified.
func (s *Server) acceptNetworkGeneration(ctx context.Context, ws, source, before string, batch SyncBatch, b Backend) error {
	if source != batch.Source {
		return errors.New("source identity changed; old data cannot be replayed")
	}
	if err := s.Store.resetSchema(); err != nil {
		return err
	}
	var id, old, after string
	var expires int64
	err := s.Store.db.QueryRowContext(ctx, `SELECT id,before_reset,after_reset,expires FROM portal_network_resets WHERE workspace=?`, ws).Scan(&id, &old, &after, &expires)
	if errors.Is(err, sql.ErrNoRows) && before != batch.Reset && s.desktopModeSwitch(ctx, ws, batch) {
		for _, result := range batch.Results {
			var proof struct {
				ResetAt string `json:"resetAt"`
			}
			if result.Code == 200 && json.Unmarshal(result.Body, &proof) == nil && proof.ResetAt == batch.Reset {
				if err = s.queueNetworkReset(ctx, ws, Control{ID: result.ID, Reset: before, Expires: time.Now().Add(30 * time.Second)}); err != nil {
					return err
				}
				id, old, after, err = result.ID, before, "", nil
				break
			}
		}
	}
	if before == batch.Reset && after == "" {
		if err == nil {
			failed := false
			for _, r := range batch.Results {
				if r.ID == id && r.Code >= 400 {
					failed = true
				}
			}
			if failed || time.Now().UnixNano() > expires {
				_, err = s.Store.db.ExecContext(ctx, `DELETE FROM portal_network_resets WHERE workspace=? AND id=?`, ws, id)
				return err
			}
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return nil
	}
	if err != nil || old != before || (after != "" && after != batch.Reset) {
		return errors.New("reset generation changed without an authorized owner reset")
	}
	cutoff, err := time.Parse(time.RFC3339Nano, batch.Reset)
	if err != nil || cutoff.IsZero() || batch.Sequence != 1 {
		return errors.New("invalid reset generation boundary")
	}
	acknowledged := false
	for _, r := range batch.Results {
		var result struct {
			ResetAt string `json:"resetAt"`
		}
		if r.ID == id && r.Code == 200 && json.Unmarshal(r.Body, &result) == nil && result.ResetAt == batch.Reset {
			acknowledged = true
		}
	}
	if !acknowledged {
		return errors.New("reset requires the collector's matching acknowledgement")
	}
	if _, err = s.Store.db.ExecContext(ctx, `UPDATE portal_network_resets SET after_reset=? WHERE workspace=? AND id=?`, batch.Reset, ws, id); err != nil {
		return err
	}
	tx, err := b.Replica.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer cleanup.Rollback(tx)
	for _, table := range append(append([]string{}, SyncTables...), "imported_batches", "portal_sync_receipt") {
		if _, err = tx.ExecContext(ctx, `DELETE FROM `+table); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	central, err := s.Store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer cleanup.Rollback(central)
	if _, err = central.ExecContext(ctx, `DELETE FROM portal_events WHERE workspace=?`, ws); err != nil {
		return err
	}
	// Sender settings, accounts, invitations, credentials and other workspaces stay.
	for _, table := range []string{"portal_email_seen", "portal_email_deliveries"} {
		var exists int
		if err = central.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			continue
		}
		statement := `DELETE FROM portal_email_seen WHERE workspace=?`
		if table == "portal_email_deliveries" {
			statement = `UPDATE portal_email_deliveries SET state='cancelled',error='Network data was reset' WHERE workspace=? AND kind IN ('alert','digest','audit') AND state IN ('queued','retry')`
		}
		if _, err = central.ExecContext(ctx, statement, ws); err != nil {
			return err
		}
	}
	if _, err = central.ExecContext(ctx, `UPDATE portal_collectors SET reset=?,status='{}' WHERE workspace=?`, batch.Reset, ws); err != nil {
		return err
	}
	if _, err = central.ExecContext(ctx, `DELETE FROM portal_network_resets WHERE workspace=? AND id=?`, ws, id); err != nil {
		return err
	}
	return central.Commit()
}
