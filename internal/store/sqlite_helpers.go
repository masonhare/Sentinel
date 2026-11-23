package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"project-sentinel/internal/cleanup"
)

// StatementCache caches prepared statements thread-safely across store operations.
type StatementCache struct {
	db    *sql.DB
	mu    sync.RWMutex
	stmts map[string]*cachedStmtEntry
}

type cachedStmtEntry struct {
	stmt *sql.Stmt
	err  error
}

// NewStatementCache allocates a thread-safe statement cache for db.
func NewStatementCache(db *sql.DB) *StatementCache {
	return &StatementCache{
		db:    db,
		stmts: make(map[string]*cachedStmtEntry),
	}
}

// Prepare returns a cached prepared statement for query, preparing it on demand.
func (c *StatementCache) Prepare(ctx context.Context, query string) (*sql.Stmt, error) {
	if c == nil || c.db == nil {
		return nil, sql.ErrConnDone
	}

	c.mu.RLock()
	entry, ok := c.stmts[query]
	c.mu.RUnlock()
	if ok {
		return entry.stmt, entry.err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	// Double-check after acquiring write lock
	if entry, ok := c.stmts[query]; ok {
		return entry.stmt, entry.err
	}

	stmt, err := c.db.PrepareContext(ctx, query)
	c.stmts[query] = &cachedStmtEntry{stmt: stmt, err: err}
	return stmt, err
}

// QueryContext executes query through the cached statement.
func (c *StatementCache) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	stmt, err := c.Prepare(ctx, query)
	if err != nil {
		return nil, err
	}
	return stmt.QueryContext(ctx, args...)
}

// QueryRowContext executes query through the cached statement.
func (c *StatementCache) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	stmt, err := c.Prepare(ctx, query)
	if err != nil {
		// Fallback to db directly on error
		return c.db.QueryRowContext(ctx, query, args...)
	}
	return stmt.QueryRowContext(ctx, args...)
}

// ExecContext executes statement through the cached statement.
func (c *StatementCache) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	stmt, err := c.Prepare(ctx, query)
	if err != nil {
		return nil, err
	}
	return stmt.ExecContext(ctx, args...)
}

// Len returns the count of prepared statements currently cached.
func (c *StatementCache) Len() int {
	if c == nil {
		return 0
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.stmts)
}

// Close closes all cached prepared statements and clears the cache.
func (c *StatementCache) Close() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	var firstErr error
	for _, entry := range c.stmts {
		if entry.stmt != nil {
			if err := entry.stmt.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	c.stmts = make(map[string]*cachedStmtEntry)
	return firstErr
}

// ConfigureOptimizedSQLite fine-tunes SQLite connection pool, busy wait timeout,
// cache size, and write-ahead log (WAL) mode for performance and concurrency.
// In database/sql, PRAGMAs are connection-local. Setting MaxOpenConns to 1 per
// store guarantees connection-local PRAGMA busy_timeout (10,000ms), synchronous,
// and cache_size settings are consistently retained across all queries without
// database lock collisions across goroutines, while WAL mode enables independent
// store instances (e.g. background capture writes and live dashboard polling) to run concurrently.
func ConfigureOptimizedSQLite(ctx context.Context, db *sql.DB, path string) error {
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	// Set 10,000ms busy wait timeout to eliminate database lock contention
	if _, err := db.ExecContext(ctx, `PRAGMA busy_timeout = 10000`); err != nil {
		return fmt.Errorf("set busy_timeout: %w", err)
	}

	// NORMAL synchronous mode is safe with WAL and dramatically speeds up batch writes
	if _, err := db.ExecContext(ctx, `PRAGMA synchronous = NORMAL`); err != nil {
		return fmt.Errorf("set synchronous: %w", err)
	}

	// 32MB page cache (-32000 KiB) for fast aggregation and window lookups
	if _, err := db.ExecContext(ctx, `PRAGMA cache_size = -32000`); err != nil {
		return fmt.Errorf("set cache_size: %w", err)
	}

	// Enable WAL journal mode for concurrent readers and writer
	var mode string
	if err := db.QueryRowContext(ctx, `PRAGMA journal_mode = WAL`).Scan(&mode); err != nil {
		return fmt.Errorf("enable WAL mode: %w", err)
	}
	if mode != "wal" && mode != "memory" {
		return fmt.Errorf("SQLite journal mode %q does not support the required concurrent reads", mode)
	}
	return nil
}

// ExplainQueryPlan runs EXPLAIN QUERY PLAN on the given query and returns the explanation lines.
func ExplainQueryPlan(ctx context.Context, db *sql.DB, query string, args ...any) ([]string, error) {
	rows, err := db.QueryContext(ctx, "EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		return nil, fmt.Errorf("explain query plan: %w", err)
	}
	defer cleanup.Close(rows)

	var lines []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			return nil, fmt.Errorf("scan query plan: %w", err)
		}
		lines = append(lines, detail)
	}
	return lines, rows.Err()
}

// PlanUsesIndex reports whether any step of the query plan references indexName.
func PlanUsesIndex(planLines []string, indexName string) bool {
	for _, line := range planLines {
		if strings.Contains(line, indexName) {
			return true
		}
	}
	return false
}

// IsSQLiteFull reports whether err represents a disk-full condition (SQLITE_FULL).
func IsSQLiteFull(err error) bool {
	if err == nil {
		return false
	}
	type coder interface {
		Code() int
	}
	var ce coder
	if errors.As(err, &ce) {
		if ce.Code()&0xff == sqlite3.SQLITE_FULL {
			return true
		}
	}
	var se *sqlite.Error
	if errors.As(err, &se) {
		code := se.Code() & 0xff
		if code == sqlite3.SQLITE_FULL {
			return true
		}
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "sqlite_full") ||
		strings.Contains(msg, "database or disk is full") ||
		strings.Contains(msg, "disk full")
}

// IsSQLiteReadOnly reports whether err represents a read-only database condition (SQLITE_READONLY).
func IsSQLiteReadOnly(err error) bool {
	if err == nil {
		return false
	}
	type coder interface {
		Code() int
	}
	var ce coder
	if errors.As(err, &ce) {
		if ce.Code()&0xff == sqlite3.SQLITE_READONLY {
			return true
		}
	}
	var se *sqlite.Error
	if errors.As(err, &se) {
		code := se.Code() & 0xff
		if code == sqlite3.SQLITE_READONLY {
			return true
		}
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "sqlite_readonly") ||
		strings.Contains(msg, "attempt to write a readonly database") ||
		strings.Contains(msg, "readonly")
}

// IsStorageExhausted reports whether err is due to disk-full (SQLITE_FULL) or read-only (SQLITE_READONLY) constraints.
func IsStorageExhausted(err error) bool {
	return IsSQLiteFull(err) || IsSQLiteReadOnly(err)
}
