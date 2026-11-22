package portal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"project-sentinel/internal/cleanup"
	"strings"
)

// ImportSnapshot is an offline operator action. VACUUM INTO makes a consistent
// snapshot including committed WAL data without changing or moving the source.
// The target must be new or empty; an existing managed database is kept as backup.
func (s *Store) ImportSnapshot(ctx context.Context, source, dir, workspace, ownerEmail string) error {
	var role string
	err := s.db.QueryRowContext(ctx, `SELECT m.role FROM portal_members m JOIN portal_users u ON u.id=m.user_id WHERE m.workspace=? AND u.email=?`, workspace, strings.ToLower(strings.TrimSpace(ownerEmail))).Scan(&role)
	if err != nil || role != "owner" {
		return errors.New("workspace and owner email must match an existing owner membership")
	}
	if workspace == "" || strings.ContainsAny(workspace, "/\\.") {
		return ErrDenied
	}
	abs, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	if fi, e := os.Stat(abs); e != nil || fi.IsDir() {
		return errors.New("source database does not exist")
	}
	target := filepath.Join(dir, workspace+".db")
	absTarget, _ := filepath.Abs(target)
	if strings.EqualFold(abs, absTarget) {
		return errors.New("source must differ from managed workspace database")
	}
	openRead := func(path string) (*sql.DB, error) {
		uriPath := filepath.ToSlash(path)
		if filepath.VolumeName(path) != "" && !strings.HasPrefix(uriPath, "/") {
			uriPath = "/" + uriPath
		}
		u := url.URL{Scheme: "file", Path: uriPath}
		return sql.Open("sqlite", u.String()+"?mode=ro")
	}
	src, err := openRead(abs)
	if err != nil {
		return err
	}
	defer cleanup.Close(src)
	for _, table := range []string{"observations", "baselines", "behavioral_changes"} {
		var n int
		// Table names are constants, never user input.
		if e := src.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&n); e != nil {
			return e
		}
		if table == "observations" && n != 1 {
			return errors.New("source is not a Sentinel observation database")
		}
	}
	if _, err = os.Stat(target); err == nil {
		dst, e := openRead(absTarget)
		if e != nil {
			return e
		}
		for _, table := range []string{"observations", "baseline_snapshots", "behavioral_changes"} {
			var exists, n int
			e = dst.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&exists)
			if e == nil && exists > 0 {
				e = dst.QueryRowContext(ctx, `SELECT count(*) FROM `+table).Scan(&n)
			}
			if e != nil || n > 0 {
				cleanup.Close(dst)
				return errors.New("target workspace is not empty; import refused")
			}
		}
		cleanup.Close(dst)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err = os.Stat(target + "-wal"); err == nil {
		return errors.New("target WAL exists; shut down the portal cleanly before import")
	}
	temp, err := os.CreateTemp(dir, "import-*.db")
	if err != nil {
		return err
	}
	name := temp.Name()
	cleanup.Close(temp)
	cleanup.Remove(name)
	defer cleanup.Remove(name)
	if _, err = src.ExecContext(ctx, `VACUUM INTO ?`, name); err != nil {
		return fmt.Errorf("snapshot source: %w", err)
	}
	backup := target + ".before-import"
	if _, err = os.Stat(target); err == nil {
		if _, e := os.Stat(backup); !errors.Is(e, os.ErrNotExist) {
			return errors.New("previous import backup exists; preserve it elsewhere before retrying")
		}
		if err = os.Rename(target, backup); err != nil {
			return err
		}
	}
	if err = os.Rename(name, target); err != nil {
		if _, e := os.Stat(backup); e == nil {
			_ = os.Rename(backup, target)
		}
		return err
	}
	return nil
}
