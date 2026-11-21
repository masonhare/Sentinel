package portal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"project-sentinel/internal/cleanup"
	"strings"
)

func clearDesktopReplica(ctx context.Context, b Backend) error {
	if b.Replica == nil {
		return nil
	}
	tx, err := b.Replica.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer cleanup.Rollback(tx)
	for _, table := range append(append([]string{}, SyncTables...), "imported_batches", "portal_sync_receipt") {
		var n int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			if _, err = tx.ExecContext(ctx, `DELETE FROM `+table); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *Server) clearUnpairedDesktop(ctx context.Context, ws string) error {
	if err := s.Store.collectorSchema(); err != nil {
		return err
	}
	if s.Factory != nil {
		b, err := s.backend(ws)
		if err != nil {
			return err
		}
		if err = clearDesktopReplica(ctx, b); err != nil {
			return err
		}
		if b.Reload != nil {
			if err = b.Reload(ctx); err != nil {
				return err
			}
		}
	}
	if _, err := s.Store.db.ExecContext(ctx, `DELETE FROM portal_events WHERE workspace=?`, ws); err != nil {
		return err
	}
	_, err := s.Store.db.ExecContext(ctx, `DELETE FROM portal_collectors WHERE workspace=?`, ws)
	return err
}

// ConsolidateDesktopWorkspaces upgrades split owner collections into one workspace.
// Upgrade the former live/demo workspace split into one owner collection. The
// current machine credential picks its canonical workspace; invitations and
// investigator access follow that workspace, never an unrelated owner account.
// Called before serving requests. Retrying after interruption is idempotent.
func (s *Server) ConsolidateDesktopWorkspaces(ctx context.Context) error {
	if err := s.Store.collectorSchema(); err != nil {
		return err
	}
	preferred := ""
	key, err := os.ReadFile(s.DesktopCredentialFile)
	if err == nil {
		err = s.Store.db.QueryRowContext(ctx, `SELECT workspace FROM portal_collectors WHERE token=?`, hash(strings.TrimSpace(string(key)))).Scan(&preferred)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	rows, err := s.Store.db.QueryContext(ctx, `SELECT user_id,workspace FROM portal_members WHERE role='owner' ORDER BY user_id,workspace`)
	if err != nil {
		return err
	}
	groups := map[string][]string{}
	for rows.Next() {
		var user, ws string
		if err = rows.Scan(&user, &ws); err != nil {
			cleanup.Close(rows)
			return err
		}
		groups[user] = append(groups[user], ws)
	}
	if err = rows.Err(); err != nil {
		cleanup.Close(rows)
		return err
	}
	cleanup.Close(rows)
	for _, owned := range groups {
		canonical := owned[0]
		for _, ws := range owned {
			if ws == preferred {
				canonical = ws
			}
		}
		for _, old := range owned {
			if old == canonical {
				continue
			}
			if s.Factory != nil {
				b, e := s.backend(old)
				if e != nil {
					return e
				}
				if e = clearDesktopReplica(ctx, b); e != nil {
					return e
				}
			}
			tx, e := s.Store.db.BeginTx(ctx, nil)
			if e != nil {
				return e
			}
			// Each step is scoped by the retired workspace. Existing canonical settings
			// win; missing settings are carried across from the old demo workspace.
			statements := []struct {
				query string
				args  []any
			}{
				{`INSERT OR IGNORE INTO portal_members SELECT ?,user_id,role FROM portal_members WHERE workspace=?`, []any{canonical, old}},
				{`UPDATE portal_invites SET workspace=? WHERE workspace=?`, []any{canonical, old}},
				{`UPDATE portal_workspace_aliases SET workspace=? WHERE workspace=?`, []any{canonical, old}},
				{`INSERT OR REPLACE INTO portal_workspace_aliases VALUES(?,?)`, []any{old, canonical}},
			}
			for _, table := range []string{"portal_email_config", "portal_email_deliveries", "portal_email_seen", "portal_network_resets"} {
				var n int
				if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&n); e != nil {
					break
				}
				if n == 0 {
					continue
				}
				if table == "portal_email_config" {
					var raw string
					loadErr := tx.QueryRowContext(ctx, `SELECT value FROM portal_email_config WHERE workspace=?`, old).Scan(&raw)
					if loadErr != nil && !errors.Is(loadErr, sql.ErrNoRows) {
						e = loadErr
						break
					}
					if loadErr == nil {
						if s.Email != nil {
							var saved savedEmail
							if e = json.Unmarshal([]byte(raw), &saved); e != nil {
								break
							}
							if saved.Cipher != "" {
								secret, unlockErr := s.Email.unseal(old, saved.Cipher)
								if unlockErr != nil {
									e = unlockErr
									break
								}
								if saved.Cipher, e = s.Email.seal(canonical, secret); e != nil {
									break
								}
							}
							encoded, encodeErr := json.Marshal(saved)
							if encodeErr != nil {
								e = encodeErr
								break
							}
							raw = string(encoded)
						}
						statements = append(statements, struct {
							query string
							args  []any
						}{`INSERT OR IGNORE INTO portal_email_config VALUES(?,?)`, []any{canonical, raw}})
					}
				}
				if table == "portal_email_deliveries" {
					statements = append(statements, struct {
						query string
						args  []any
					}{`UPDATE portal_email_deliveries SET state='cancelled',error='Owner collections consolidated' WHERE workspace=? AND state IN ('queued','retry')`, []any{old}})
					continue
				}
				statements = append(statements, struct {
					query string
					args  []any
				}{`DELETE FROM ` + table + ` WHERE workspace=?`, []any{old}})
			}
			statements = append(statements,
				struct {
					query string
					args  []any
				}{`DELETE FROM portal_events WHERE workspace=?`, []any{old}},
				struct {
					query string
					args  []any
				}{`DELETE FROM portal_collectors WHERE workspace=?`, []any{old}},
				struct {
					query string
					args  []any
				}{`DELETE FROM portal_members WHERE workspace=?`, []any{old}},
				struct {
					query string
					args  []any
				}{`DELETE FROM portal_workspaces WHERE id=?`, []any{old}},
			)
			if e == nil {
				for _, statement := range statements {
					if _, e = tx.ExecContext(ctx, statement.query, statement.args...); e != nil {
						break
					}
				}
			}
			if e != nil {
				cleanup.Rollback(tx)
				return e
			}
			if e = tx.Commit(); e != nil {
				return e
			}
		}
		if _, err = s.Store.db.ExecContext(ctx, `UPDATE portal_workspaces SET name='My network' WHERE id=?`, canonical); err != nil {
			return err
		}
	}
	return nil
}

// Only the launcher-selected mode and saved machine credential authorize a
// mode transition. A remote viewer or changed source cannot request this.
func (s *Server) desktopModeSwitch(ctx context.Context, ws string, batch SyncBatch) bool {
	if s.DesktopCredentialFile == "" || (s.DesktopMode != "live" && s.DesktopMode != "demo") || batch.Demo != (s.DesktopMode == "demo") {
		return false
	}
	state, err := s.Store.Collector(ctx, ws)
	if err != nil || state.Demo == batch.Demo {
		return false
	}
	key, err := os.ReadFile(s.DesktopCredentialFile)
	if err != nil {
		return false
	}
	var token string
	if s.Store.db.QueryRowContext(ctx, `SELECT token FROM portal_collectors WHERE workspace=?`, ws).Scan(&token) != nil {
		return false
	}
	return token != "" && token == hash(strings.TrimSpace(string(key)))
}
