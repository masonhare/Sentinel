package store

import (
	"context"
	"database/sql"
	"project-sentinel/internal/cleanup"
	"project-sentinel/internal/core"
	"sort"
	"time"
)

const listSummariesSQL = `SELECT id,device_id,summary,risk,status,created_at_unix_nano,updated_at_unix_nano,notification_status,notified_at_unix_nano,notification_error FROM behavioral_changes ORDER BY created_at_unix_nano,id`

// ListSummaries returns finding summaries without full evidence payloads.
func (s *SQLiteChangeStore) ListSummaries(ctx context.Context) ([]core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows *sql.Rows
	var err error
	if s.stmtCache != nil {
		rows, err = s.stmtCache.QueryContext(ctx, listSummariesSQL)
	} else {
		rows, err = s.db.QueryContext(ctx, listSummariesSQL)
	}
	if err != nil {
		return nil, err
	}
	defer cleanup.Close(rows)
	result := []core.BehavioralChange{}
	for rows.Next() {
		var c core.BehavioralChange
		var created, updated, notified int64
		var notifStatus, notifErr string
		if err = rows.Scan(&c.ID, &c.DeviceID, &c.Summary, &c.Risk, &c.Status, &created, &updated, &notifStatus, &notified, &notifErr); err != nil {
			return nil, err
		}
		c.CreatedAt = time.Unix(0, created).UTC()
		c.UpdatedAt = time.Unix(0, updated).UTC()
		c.NotificationStatus = core.NotificationStatus(notifStatus)
		if c.NotificationStatus == "" {
			c.NotificationStatus = core.NotificationNone
		}
		if notified != 0 {
			c.NotifiedAt = time.Unix(0, notified).UTC()
		}
		c.NotificationError = notifErr
		result = append(result, c)
	}
	return result, rows.Err()
}

// ListSummaries returns finding summaries without full evidence payloads.
func (s *ChangeMemoryStore) ListSummaries(ctx context.Context) ([]core.BehavioralChange, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]core.BehavioralChange, 0, len(s.changes))
	for _, c := range s.changes {
		notif := c.NotificationStatus
		if notif == "" {
			notif = core.NotificationNone
		}
		result = append(result, core.BehavioralChange{
			ID:                 c.ID,
			DeviceID:           c.DeviceID,
			Summary:            c.Summary,
			Risk:               c.Risk,
			Status:             c.Status,
			CreatedAt:          c.CreatedAt,
			UpdatedAt:          c.UpdatedAt,
			NotificationStatus: notif,
			NotifiedAt:         c.NotifiedAt,
			NotificationError:  c.NotificationError,
		})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].ID < result[j].ID
		}
		return result[i].CreatedAt.Before(result[j].CreatedAt)
	})
	return result, nil
}
