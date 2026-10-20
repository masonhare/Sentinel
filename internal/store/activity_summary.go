package store

import (
	"context"
	"project-sentinel/internal/core"
	"strings"
	"time"
)

func (s *SQLiteObservationStore) ActivitySummary(ctx context.Context, id string, start, end time.Time) (core.ActivitySummary, error) {
	result := core.ActivitySummary{DeviceID: id, Start: start.UTC(), End: end.UTC(), Protocols: []core.ActivityBucket{}, Destinations: []core.ActivityBucket{}}
	if strings.TrimSpace(id) == "" {
		return result, core.ErrInvalidDeviceID
	}
	if err := core.ValidateObservationWindow(start, end); err != nil {
		return result, err
	}
	// A read transaction makes protocol and destination totals one consistent view
	// while live collection continues writing in WAL mode.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	args := []any{id, start.UTC().UnixNano(), end.UTC().UnixNano()}
	rows, err := tx.QueryContext(ctx, `SELECT protocol,COUNT(*),SUM(bytes),SUM(connections) FROM observations WHERE device_id=? AND observed_at_unix_nano>=? AND observed_at_unix_nano<? GROUP BY protocol ORDER BY protocol`, args...)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var v core.ActivityBucket
		if err = rows.Scan(&v.Name, &v.Observations, &v.Bytes, &v.Connections); err != nil {
			rows.Close()
			return result, err
		}
		result.Protocols = append(result.Protocols, v)
		result.Observations += v.Observations
		result.Bytes += v.Bytes
		result.Connections += v.Connections
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	err = tx.QueryRowContext(ctx, `SELECT COUNT(DISTINCT destination) FROM observations WHERE device_id=? AND observed_at_unix_nano>=? AND observed_at_unix_nano<?`, args...).Scan(&result.UniqueDestinations)
	if err != nil {
		return result, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT destination,COUNT(*),SUM(bytes),SUM(connections) FROM observations WHERE device_id=? AND observed_at_unix_nano>=? AND observed_at_unix_nano<? GROUP BY destination ORDER BY SUM(bytes) DESC,destination LIMIT 50`, args...)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var v core.ActivityBucket
		if err = rows.Scan(&v.Name, &v.Observations, &v.Bytes, &v.Connections); err != nil {
			rows.Close()
			return result, err
		}
		result.Destinations = append(result.Destinations, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	return result, tx.Commit()
}
