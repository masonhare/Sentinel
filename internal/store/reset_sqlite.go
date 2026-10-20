package store

import (
	"context"
	"database/sql"
	"os"
	"project-sentinel/internal/core"
)

// SameSQLiteNetwork refuses mixed/custom stores before destructive SQL runs.
func SameSQLiteNetwork(ctx context.Context, reference *sql.DB, o core.ObservationStore, b core.BaselineStore, c core.ChangeStore) (bool, error) {
	observations, okO := o.(*SQLiteObservationStore)
	baselines, okB := b.(*SQLiteBaselineStore)
	changes, okC := c.(*SQLiteChangeStore)
	if !okO || !okB || !okC {
		return false, nil
	}
	var referencePath string
	if err := reference.QueryRowContext(ctx, "SELECT file FROM pragma_database_list WHERE name='main'").Scan(&referencePath); err != nil {
		return false, err
	}
	if referencePath == "" {
		return false, nil
	}
	file, err := os.Stat(referencePath)
	if err != nil {
		return false, err
	}
	for _, db := range []*sql.DB{observations.db, baselines.db, changes.db} {
		var path string
		if err = db.QueryRowContext(ctx, "SELECT file FROM pragma_database_list WHERE name='main'").Scan(&path); err != nil {
			return false, err
		}
		info, err := os.Stat(path)
		if err != nil {
			return false, err
		}
		if !os.SameFile(file, info) {
			return false, nil
		}
	}
	return true, nil
}
