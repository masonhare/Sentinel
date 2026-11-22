package portal

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"project-sentinel/internal/cleanup"
)

var errPasswordPolicy = errors.New("new password must contain 12–1024 characters and differ from the current password")

func verifyAccountPassword(ctx context.Context, tx *sql.Tx, id, current string) error {
	var salt, want string
	if err := tx.QueryRowContext(ctx, `SELECT salt,password FROM portal_users WHERE id=? AND NOT EXISTS (SELECT 1 FROM portal_disabled WHERE user_id=?)`, id, id).Scan(&salt, &want); err != nil {
		return ErrDenied
	}
	got, err := password(current, salt)
	if err != nil || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return ErrDenied
	}
	return nil
}

// ChangePassword verifies the latest hash and revokes all sessions atomically.
func (s *Store) ChangePassword(ctx context.Context, u User, current, next string) error {
	if len(next) < 12 || len(next) > 1024 || next == current {
		return errPasswordPolicy
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer cleanup.Rollback(tx)
	if err = verifyAccountPassword(ctx, tx, u.ID, current); err != nil {
		return err
	}
	salt := secret()
	digest, err := password(next, salt)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE portal_users SET salt=?,password=? WHERE id=?`, salt, digest, u.ID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM portal_sessions WHERE user_id=?`, u.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteAccount closes owned workspaces and revokes their sharing and collector
// credentials. Existing network files remain on the host; they are not reassigned.
func (s *Store) DeleteAccount(ctx context.Context, u User, current string) ([]string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer cleanup.Rollback(tx)
	if err = verifyAccountPassword(ctx, tx, u.ID, current); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT workspace FROM portal_members WHERE user_id=? AND role='owner'`, u.ID)
	if err != nil {
		return nil, err
	}
	owned := []string{}
	for rows.Next() {
		var ws string
		if err = rows.Scan(&ws); err != nil {
			rows.Close()
			return nil, err
		}
		owned = append(owned, ws)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	exists := func(table string) (bool, error) {
		var n int
		err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&n)
		return n != 0, err
	}
	for _, ws := range owned {
		if ok, e := exists("portal_email_digest_items"); e != nil {
			return nil, e
		} else if ok {
			if _, err = tx.ExecContext(ctx, `DELETE FROM portal_email_digest_items WHERE delivery IN (SELECT id FROM portal_email_deliveries WHERE workspace=?)`, ws); err != nil {
				return nil, err
			}
		}
		for _, table := range []string{"portal_email_deliveries", "portal_email_config", "portal_email_seen", "portal_network_resets", "portal_collectors", "portal_invites", "portal_events", "portal_workspace_aliases", "portal_members"} {
			ok, e := exists(table)
			if e != nil {
				return nil, e
			}
			if !ok {
				continue
			}
			if _, err = tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE workspace=?`, ws); err != nil {
				return nil, err
			}
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM portal_workspaces WHERE id=?`, ws); err != nil {
			return nil, err
		}
	}
	for _, query := range []string{`DELETE FROM portal_sessions WHERE user_id=?`, `DELETE FROM portal_members WHERE user_id=?`, `DELETE FROM portal_disabled WHERE user_id=?`, `UPDATE portal_events SET user_id='',author='Deleted account' WHERE user_id=?`, `DELETE FROM portal_users WHERE id=?`} {
		if _, err = tx.ExecContext(ctx, query, u.ID); err != nil {
			return nil, err
		}
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM portal_invites WHERE email=?`, u.Email); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM portal_password_resets WHERE user_id=?`, u.ID); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return owned, nil
}

func (s *Server) accountAction(w http.ResponseWriter, r *http.Request, u User) bool {
	path := r.URL.Path
	if path != "/api/portal/account/password" && path != "/api/portal/account/delete" {
		return false
	}
	if r.Method != "POST" {
		w.Header().Set("Allow", "POST")
		failure(w, 405, "use POST")
		return true
	}
	var req struct {
		Current      string `json:"currentPassword"`
		Next         string `json:"newPassword"`
		Confirmation string `json:"confirmation"`
	}
	if !body(w, r, &req) {
		return true
	}
	if len(req.Current) == 0 || len(req.Current) > 1024 {
		failure(w, 400, "Enter your current password.")
		return true
	}
	if !s.Store.Attempt(r.Context(), "account-security:"+u.ID) {
		failure(w, 429, "Too many attempts. Try again in 15 minutes.")
		return true
	}
	deleting := path == "/api/portal/account/delete"
	if deleting && req.Confirmation != "DELETE MY ACCOUNT" {
		failure(w, 400, "Type DELETE MY ACCOUNT to confirm.")
		return true
	}
	var err error
	if deleting {
		// Same lock order as email scheduling: no queued message can be submitted
		// while its workspace is being removed. Already sent email cannot be recalled.
		if s.Email != nil {
			s.Email.mu.Lock()
			defer s.Email.mu.Unlock()
		}
		s.evidenceMu.Lock()
		defer s.evidenceMu.Unlock()
		var owned []string
		owned, err = s.Store.DeleteAccount(r.Context(), u, req.Current)
		if err == nil {
			s.mu.Lock()
			for _, ws := range owned {
				for id, pending := range s.controls {
					if pending.workspace == ws {
						select {
						case pending.result <- ControlResult{Code: 403, Body: []byte(`{"error":"Workspace closed"}`)}:
						default:
						}
						delete(s.controls, id)
					}
				}
			}
			s.mu.Unlock()
		}
	} else {
		err = s.Store.ChangePassword(r.Context(), u, req.Current, req.Next)
	}
	if err != nil {
		if errors.Is(err, ErrDenied) {
			failure(w, 403, "Current password is incorrect.")
		} else if errors.Is(err, errPasswordPolicy) {
			failure(w, 400, err.Error())
		} else {
			failure(w, 503, "Account could not be updated. Try again.")
		}
		return true
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
	jsonReply(w, 200, map[string]bool{"ok": true})
	return true
}
