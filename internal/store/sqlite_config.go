package store

import (
	"context"
	"database/sql"
)

// configureSQLite permits dashboard/detector reads during capture writes.
// Each store keeps its connection pool configured with busy timeouts and WAL mode.
func configureSQLite(ctx context.Context, db *sql.DB) error {
	return ConfigureOptimizedSQLite(ctx, db, "")
}
