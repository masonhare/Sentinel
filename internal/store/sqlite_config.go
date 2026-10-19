package store

import (
	"context"
	"database/sql"
	"fmt"
)

// configureSQLite permits dashboard/detector reads during capture writes.
// Each store keeps one connection, retaining its connection-local busy timeout.
// WAL is persistent for file databases; SQLite uses memory journaling for :memory:.
func configureSQLite(ctx context.Context, db *sql.DB) error {
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.ExecContext(ctx, `PRAGMA busy_timeout = 5000`); err != nil {
		return err
	}
	var mode string
	if err := db.QueryRowContext(ctx, `PRAGMA journal_mode = WAL`).Scan(&mode); err != nil {
		return fmt.Errorf("enable concurrent SQLite reads: %w", err)
	}
	if mode != "wal" && mode != "memory" {
		return fmt.Errorf("SQLite journal mode %q does not support the required concurrent reads", mode)
	}
	return nil
}
