package store

import (
	"context"
	"database/sql"
	"project-sentinel/internal/cleanup"
	"project-sentinel/internal/core"
	"strings"
	"time"
)

const (
	activityProtoSQL     = `SELECT protocol,COUNT(*),SUM(bytes),SUM(connections) FROM observations WHERE device_id=? AND observed_at_unix_nano>=? AND observed_at_unix_nano<? GROUP BY protocol ORDER BY protocol`
	activityDestCountSQL = `SELECT COUNT(DISTINCT destination) FROM observations WHERE device_id=? AND observed_at_unix_nano>=? AND observed_at_unix_nano<?`
	activityDestSQL      = `SELECT destination,COUNT(*),SUM(bytes),SUM(connections) FROM observations WHERE device_id=? AND observed_at_unix_nano>=? AND observed_at_unix_nano<? GROUP BY destination ORDER BY SUM(bytes) DESC,destination LIMIT 50`
)

// ActivitySummary contains device traffic totals and their aggregation window.
func (s *SQLiteObservationStore) ActivitySummary(ctx context.Context, id string, start, end time.Time) (core.ActivitySummary, error) {
	result := core.ActivitySummary{DeviceID: id, Start: start.UTC(), End: end.UTC(), Protocols: []core.ActivityBucket{}, Destinations: []core.ActivityBucket{}}
	if strings.TrimSpace(id) == "" {
		return result, core.ErrInvalidDeviceID
	}
	if err := core.ValidateObservationWindow(start, end); err != nil {
		return result, err
	}

	// Prepare statements from cache before starting transaction to avoid deadlocking single-connection pools (e.g. :memory:)
	var protoStmt, destCountStmt, destStmt *sql.Stmt
	if s.stmtCache != nil {
		protoStmt, _ = s.stmtCache.Prepare(ctx, activityProtoSQL)
		destCountStmt, _ = s.stmtCache.Prepare(ctx, activityDestCountSQL)
		destStmt, _ = s.stmtCache.Prepare(ctx, activityDestSQL)
	}

	// A read transaction makes protocol and destination totals one consistent view
	// while live collection continues writing in WAL mode.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer cleanup.Rollback(tx)
	args := []any{id, start.UTC().UnixNano(), end.UTC().UnixNano()}

	var protoRows *sql.Rows
	if protoStmt != nil {
		txStmt := tx.StmtContext(ctx, protoStmt)
		defer cleanup.Close(txStmt)
		protoRows, err = txStmt.QueryContext(ctx, args...)
	} else {
		protoRows, err = tx.QueryContext(ctx, activityProtoSQL, args...)
	}
	if err != nil {
		return result, err
	}
	for protoRows.Next() {
		var v core.ActivityBucket
		if err = protoRows.Scan(&v.Name, &v.Observations, &v.Bytes, &v.Connections); err != nil {
			cleanup.Close(protoRows)
			return result, err
		}
		result.Protocols = append(result.Protocols, v)
		result.Observations += v.Observations
		result.Bytes += v.Bytes
		result.Connections += v.Connections
	}
	err = protoRows.Err()
	cleanup.Close(protoRows)
	if err != nil {
		return result, err
	}

	if destCountStmt != nil {
		txStmt := tx.StmtContext(ctx, destCountStmt)
		defer cleanup.Close(txStmt)
		err = txStmt.QueryRowContext(ctx, args...).Scan(&result.UniqueDestinations)
	} else {
		err = tx.QueryRowContext(ctx, activityDestCountSQL, args...).Scan(&result.UniqueDestinations)
	}
	if err != nil {
		return result, err
	}

	var destRows *sql.Rows
	if destStmt != nil {
		txStmt := tx.StmtContext(ctx, destStmt)
		defer cleanup.Close(txStmt)
		destRows, err = txStmt.QueryContext(ctx, args...)
	} else {
		destRows, err = tx.QueryContext(ctx, activityDestSQL, args...)
	}
	if err != nil {
		return result, err
	}
	for destRows.Next() {
		var v core.ActivityBucket
		if err = destRows.Scan(&v.Name, &v.Observations, &v.Bytes, &v.Connections); err != nil {
			cleanup.Close(destRows)
			return result, err
		}
		result.Destinations = append(result.Destinations, v)
	}
	err = destRows.Err()
	cleanup.Close(destRows)
	if err != nil {
		return result, err
	}
	return result, tx.Commit()
}
