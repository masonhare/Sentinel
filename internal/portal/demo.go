package portal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"project-sentinel/internal/cleanup"
)

// SeedDemoAccounts prepares only identities and the manager's collector pairing.
// It never seeds baselines, findings, invitations, reviews or email settings.
func (s *Store) SeedDemoAccounts(ctx context.Context, directory, credentialFile string) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS portal_demo_bootstrap(id INTEGER PRIMARY KEY CHECK(id=1))`); err != nil {
		return err
	}
	var initialized int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM portal_demo_bootstrap`).Scan(&initialized); err != nil {
		return err
	}
	markSeeded := func() error {
		_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO portal_demo_bootstrap VALUES(1)`)
		return err
	}
	path := filepath.Join(directory, "demo-accounts.json")
	type account struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	accounts := []account{{"John Manager", "john@clinic.com", secret()}, {"Bob IT", "tech@clinic.test", secret()}}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		var count int
		if err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM portal_users`).Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			return errors.New("refusing to add demo accounts to an existing non-demo account database")
		}
		raw, err = json.MarshalIndent(accounts, "", "  ")
		if err != nil {
			return err
		}
		if err = writeDemoFile(path, raw); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &accounts); err != nil {
		return err
	}
	if len(accounts) != 2 || accounts[0].Email != "john@clinic.com" || accounts[1].Email != "tech@clinic.test" {
		return errors.New("invalid demo account file")
	}
	var manager User
	for i, a := range accounts {
		var count int
		if err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM portal_users WHERE email=?`, a.Email).Scan(&count); err != nil {
			return err
		}
		if count == 0 && initialized != 0 {
			continue
		}
		if count == 0 {
			u, err := s.Register(ctx, a.Name, a.Email, a.Password, "")
			if err != nil {
				return err
			}
			if i == 0 {
				manager = u
			}
		} else if i == 0 {
			if err = s.db.QueryRowContext(ctx, `SELECT id,email,name FROM portal_users WHERE email=?`, a.Email).Scan(&manager.ID, &manager.Email, &manager.Name); err != nil {
				return err
			}
		}
	}
	if manager.ID == "" && initialized != 0 {
		return nil
	}
	var ws string
	if err = s.db.QueryRowContext(ctx, `SELECT workspace FROM portal_members WHERE user_id=? AND role='owner'`, manager.ID).Scan(&ws); err != nil {
		return err
	}
	if credentialFile == "" {
		if initialized == 0 {
			if err = s.Rename(ctx, ws, "Clinic"); err != nil {
				return err
			}
		}
		return markSeeded()
	}
	if key, readErr := os.ReadFile(credentialFile); readErr == nil {
		var paired string
		if err = s.db.QueryRowContext(ctx, `SELECT workspace FROM portal_collectors WHERE token=?`, hash(string(key))).Scan(&paired); err != nil || paired != ws {
			return errors.New("demo collector credential does not match the manager's workspace")
		}
		return markSeeded()
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return readErr
	}
	if err = s.Rename(ctx, ws, "Clinic"); err != nil {
		return err
	}
	token, err := s.Pair(ctx, ws)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(credentialFile), 0700); err != nil {
		return err
	}
	if err = writeDemoFile(credentialFile, []byte(token)); err != nil {
		return fmt.Errorf("save demo collector pairing: %w", err)
	}
	return markSeeded()
}

func writeDemoFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".demo-setup-*")
	if err != nil {
		return err
	}
	defer cleanup.Remove(f.Name())
	_, err = f.Write(data)
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
