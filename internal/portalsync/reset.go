package portalsync

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"project-sentinel/internal/cleanup"
	"project-sentinel/internal/portal"
	"time"
)

// The reset intent is saved before touching capture history. Recovery uses the
// durable learning cutoff to finish the sender transition after any restart.
func (s *Sender) recoverNetworkReset(ctx context.Context) error {
	var id, before string
	err := s.db.QueryRowContext(ctx, `SELECT id,old_reset FROM portal_sender_reset LIMIT 1`).Scan(&id, &before)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	current, err := s.Snapshot(ctx)
	if err != nil {
		return err
	}
	if current.Reset == before {
		_, err = s.db.ExecContext(ctx, `DELETE FROM portal_sender_reset WHERE id=?`, id)
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer cleanup.Rollback(tx)
	var raw string
	if err = tx.QueryRowContext(ctx, `SELECT payload FROM portal_sender_state WHERE id=1`).Scan(&raw); err != nil {
		return err
	}
	var state position
	if err = json.Unmarshal([]byte(raw), &state); err != nil {
		return err
	}
	if state.Reset != before {
		return errors.New("reset intent does not match sender generation")
	}
	state.Reset = current.Reset
	mode := current.Demo
	state.Demo = &mode
	state.Sequence = 0
	state.Cursors = map[string]int64{}
	state.Complete = map[string]bool{}
	encoded, _ := json.Marshal(state)
	if _, err = tx.ExecContext(ctx, `UPDATE portal_sender_state SET payload=? WHERE id=1`, string(encoded)); err != nil {
		return err
	}
	for _, table := range []string{"portal_sender_outbox", "portal_sender_hashes"} {
		if _, err = tx.ExecContext(ctx, `DELETE FROM `+table); err != nil {
			return err
		}
	}
	body, _ := json.Marshal(map[string]string{"resetAt": current.Reset, "message": "Network data cleared; collection continues."})
	result, _ := json.Marshal(portal.ControlResult{ID: id, Code: 200, Body: body})
	if _, err = tx.ExecContext(ctx, `INSERT INTO portal_sender_commands VALUES(?,?) ON CONFLICT(id) DO UPDATE SET result=excluded.result`, id, string(result)); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM portal_sender_commands WHERE id<>?`, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM portal_sender_reset WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// PrepareDesktopMode resets the existing source when its launch mode changes.
// A launch mode change resets the same local source, keeping one owner workspace.
func (s *Sender) PrepareDesktopMode(ctx context.Context) error {
	if err := s.recoverNetworkReset(ctx); err != nil {
		return err
	}
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT payload FROM portal_sender_state WHERE id=1`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var state position
	if err = json.Unmarshal([]byte(raw), &state); err != nil {
		return err
	}
	current, err := s.Snapshot(ctx)
	if err != nil {
		return err
	}
	if state.Demo == nil || *state.Demo == current.Demo {
		return nil
	}
	if s.Execute == nil {
		return errors.New("collector mode switch requires network reset support")
	}
	if err = s.execute(ctx, portal.Control{ID: rand.Text(), Action: "network-reset", Reset: state.Reset, Body: json.RawMessage(`{"confirmation":"RESET NETWORK"}`), Expires: time.Now().Add(30 * time.Second)}); err != nil {
		return err
	}
	if err = s.db.QueryRowContext(ctx, `SELECT payload FROM portal_sender_state WHERE id=1`).Scan(&raw); err != nil {
		return err
	}
	if err = json.Unmarshal([]byte(raw), &state); err != nil {
		return err
	}
	if state.Demo == nil || *state.Demo != current.Demo {
		return errors.New("collector mode switch could not reset the active network")
	}
	return nil
}
