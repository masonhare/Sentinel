package store

import (
	"context"
	"project-sentinel/internal/core"
	"sort"
	"time"
)

func (s *SQLiteChangeStore) ListSummaries(ctx context.Context) ([]core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.QueryContext(ctx, `SELECT id,device_id,summary,risk,status,created_at_unix_nano,updated_at_unix_nano FROM behavioral_changes ORDER BY created_at_unix_nano,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []core.BehavioralChange{}
	for rows.Next() {
		var c core.BehavioralChange
		var created, updated int64
		if err = rows.Scan(&c.ID, &c.DeviceID, &c.Summary, &c.Risk, &c.Status, &created, &updated); err != nil {
			return nil, err
		}
		c.CreatedAt = time.Unix(0, created).UTC()
		c.UpdatedAt = time.Unix(0, updated).UTC()
		result = append(result, c)
	}
	return result, rows.Err()
}
func (s *ChangeMemoryStore) ListSummaries(ctx context.Context) ([]core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]core.BehavioralChange, 0, len(s.changes))
	for _, c := range s.changes {
		result = append(result, core.BehavioralChange{ID: c.ID, DeviceID: c.DeviceID, Summary: c.Summary, Risk: c.Risk, Status: c.Status, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].ID < result[j].ID
		}
		return result[i].CreatedAt.Before(result[j].CreatedAt)
	})
	return result, nil
}
