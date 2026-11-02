package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func newTestSQLiteChangeStore(t *testing.T) *SQLiteChangeStore {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test_changes.db")
	s, err := OpenSQLiteChangeStore(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("OpenSQLiteChangeStore failed: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close failed: %v", err)
		}
	})
	return s
}

func TestSQLiteChangeStore_SaveGetAndList(t *testing.T) {
	ctx := context.Background()
	store := newTestSQLiteChangeStore(t)
	first := newTestChange(t, "chg-1", time.Now().Add(-time.Minute))
	second := newTestChange(t, "chg-2", time.Now())

	if err := store.Save(ctx, second); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}
	if err := store.Save(ctx, first); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	got, err := store.Get(ctx, "chg-2")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got.ID != "chg-2" {
		t.Fatalf("expected chg-2, got %q", got.ID)
	}

	changes, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes, got %d", len(changes))
	}
	if changes[0].ID != "chg-1" {
		t.Fatalf("expected changes sorted by creation time, got %q first", changes[0].ID)
	}
}

func TestSQLiteChangeStore_MissingChange(t *testing.T) {
	ctx := context.Background()
	store := newTestSQLiteChangeStore(t)
	_, err := store.Get(ctx, "missing")
	if !errors.Is(err, ErrChangeNotFound) {
		t.Fatalf("expected ErrChangeNotFound, got %v", err)
	}

	_, err = store.Get(ctx, "  ")
	if !errors.Is(err, ErrInvalidChangeID) {
		t.Fatalf("expected ErrInvalidChangeID, got %v", err)
	}
}

func TestSQLiteChangeStore_UpdateReview(t *testing.T) {
	ctx := context.Background()
	store := newTestSQLiteChangeStore(t)
	change := newTestChange(t, "chg-review", time.Now().UTC())

	if err := store.Save(ctx, change); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	status := core.StatusReviewing
	notes := "investigating suspicious outbound flow"
	reviewedBy := "sec-analyst"
	now := time.Now().UTC().Add(time.Second)

	updated, err := store.UpdateReview(ctx, "chg-review", core.ReviewUpdate{
		Status:     &status,
		Notes:      &notes,
		ReviewedBy: &reviewedBy,
	}, now)
	if err != nil {
		t.Fatalf("UpdateReview failed: %v", err)
	}

	if updated.Status != core.StatusReviewing {
		t.Errorf("expected status %v, got %v", core.StatusReviewing, updated.Status)
	}
	if updated.Notes != notes {
		t.Errorf("expected notes %q, got %q", notes, updated.Notes)
	}
	if updated.ReviewedBy != reviewedBy {
		t.Errorf("expected reviewedBy %q, got %q", reviewedBy, updated.ReviewedBy)
	}
	if updated.NotesUpdatedAt.IsZero() {
		t.Error("expected non-zero NotesUpdatedAt")
	}

	fetched, err := store.Get(ctx, "chg-review")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if !reflect.DeepEqual(updated, fetched) {
		t.Errorf("Get differs from UpdateReview result:\nupdated: %+v\nfetched: %+v", updated, fetched)
	}
}

func TestSQLiteChangeStore_UpdateNotification(t *testing.T) {
	ctx := context.Background()
	store := newTestSQLiteChangeStore(t)
	change := newTestChange(t, "chg-notif", time.Now().UTC())

	if err := store.Save(ctx, change); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	got, err := store.Get(ctx, "chg-notif")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if got.NotificationStatus != core.NotificationNone {
		t.Errorf("expected initial notification status none, got %q", got.NotificationStatus)
	}

	notifiedAt := time.Date(2026, 10, 15, 14, 0, 0, 0, time.UTC)
	updated, err := store.UpdateNotification(ctx, "chg-notif", core.NotificationDelivered, notifiedAt, "")
	if err != nil {
		t.Fatalf("UpdateNotification failed: %v", err)
	}
	if updated.NotificationStatus != core.NotificationDelivered {
		t.Errorf("expected delivered status, got %q", updated.NotificationStatus)
	}
	if !updated.NotifiedAt.Equal(notifiedAt) {
		t.Errorf("expected notifiedAt %v, got %v", notifiedAt, updated.NotifiedAt)
	}
	if updated.NotificationError != "" {
		t.Errorf("expected empty notification error, got %q", updated.NotificationError)
	}

	// Re-fetch to ensure persistence
	fetched, err := store.Get(ctx, "chg-notif")
	if err != nil {
		t.Fatalf("Get after update failed: %v", err)
	}
	if fetched.NotificationStatus != core.NotificationDelivered {
		t.Errorf("expected persisted delivered status, got %q", fetched.NotificationStatus)
	}

	// Update to failed with error
	failedAt := notifiedAt.Add(time.Minute)
	failedUpdated, err := store.UpdateNotification(ctx, "chg-notif", core.NotificationFailed, failedAt, "webhook connection timeout")
	if err != nil {
		t.Fatalf("UpdateNotification failed error update: %v", err)
	}
	if failedUpdated.NotificationStatus != core.NotificationFailed {
		t.Errorf("expected failed status, got %q", failedUpdated.NotificationStatus)
	}
	if failedUpdated.NotificationError != "webhook connection timeout" {
		t.Errorf("expected error string preserved, got %q", failedUpdated.NotificationError)
	}

	// Verify Save preserves notification status
	if err := store.Save(ctx, change); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	preserved, err := store.Get(ctx, "chg-notif")
	if err != nil {
		t.Fatalf("Get after save failed: %v", err)
	}
	if preserved.NotificationStatus != core.NotificationFailed {
		t.Errorf("expected notification status preserved across Save, got %q", preserved.NotificationStatus)
	}
	if preserved.NotificationError != "webhook connection timeout" {
		t.Errorf("expected notification error preserved across Save, got %q", preserved.NotificationError)
	}
}

func TestSQLiteChangeStore_MigrationBackwardCompatibility(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "legacy_migration.db")

	// 1. Create a legacy table without notification columns
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open raw db: %v", err)
	}
	_, err = rawDB.ExecContext(ctx, `CREATE TABLE behavioral_changes (
		id TEXT PRIMARY KEY NOT NULL,
		device_id TEXT NOT NULL,
		summary TEXT NOT NULL,
		risk TEXT NOT NULL,
		status TEXT NOT NULL,
		created_at_unix_nano INTEGER NOT NULL,
		updated_at_unix_nano INTEGER NOT NULL,
		evidence_json TEXT NOT NULL,
		notes TEXT NOT NULL DEFAULT '',
		reviewed_by TEXT NOT NULL DEFAULT '',
		notes_updated_at_unix_nano INTEGER NOT NULL DEFAULT 0
	)`)
	if err != nil {
		t.Fatalf("create legacy table: %v", err)
	}

	now := time.Date(2026, 9, 21, 10, 0, 0, 0, time.UTC)
	evidenceJSON := `[{"DeviceID":"legacy-dev","Destination":"example.com","Protocol":"tcp","Bytes":100,"Connections":1,"ObservedAt":"2026-09-21T10:00:00Z"}]`
	_, err = rawDB.ExecContext(ctx, `INSERT INTO behavioral_changes (
		id, device_id, summary, risk, status, created_at_unix_nano, updated_at_unix_nano, evidence_json, notes, reviewed_by, notes_updated_at_unix_nano
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"legacy-001", "legacy-dev", "legacy change", "high", "detected",
		now.UnixNano(), now.UnixNano(), evidenceJSON, "", "", 0)
	if err != nil {
		t.Fatalf("insert legacy row: %v", err)
	}
	if err := rawDB.Close(); err != nil {
		t.Fatalf("close raw db: %v", err)
	}

	// 2. Open via OpenSQLiteChangeStore, which runs migrations
	store, err := OpenSQLiteChangeStore(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenSQLiteChangeStore migration failed: %v", err)
	}
	defer store.Close()

	// 3. Read legacy row
	legacy, err := store.Get(ctx, "legacy-001")
	if err != nil {
		t.Fatalf("Get legacy row failed: %v", err)
	}
	if legacy.NotificationStatus != core.NotificationNone {
		t.Errorf("expected default notification status none, got %q", legacy.NotificationStatus)
	}
	if !legacy.NotifiedAt.IsZero() {
		t.Errorf("expected zero NotifiedAt, got %v", legacy.NotifiedAt)
	}
	if legacy.NotificationError != "" {
		t.Errorf("expected empty NotificationError, got %q", legacy.NotificationError)
	}

	// 4. Update notification on legacy row
	deliveredAt := now.Add(time.Hour)
	updated, err := store.UpdateNotification(ctx, "legacy-001", core.NotificationDelivered, deliveredAt, "")
	if err != nil {
		t.Fatalf("UpdateNotification on migrated row failed: %v", err)
	}
	if updated.NotificationStatus != core.NotificationDelivered {
		t.Errorf("expected delivered status, got %q", updated.NotificationStatus)
	}

	// 5. Verify list
	all, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(all) != 1 || all[0].NotificationStatus != core.NotificationDelivered {
		t.Errorf("unexpected list output: %+v", all)
	}
}

func TestSQLiteChangeStore_UpdateStatusValidation(t *testing.T) {
	ctx := context.Background()
	s := newTestSQLiteChangeStore(t)
	original := newTestChange(t, "change", time.Now().UTC())
	if err := s.Save(ctx, original); err != nil {
		t.Fatal(err)
	}
	for _, status := range []core.ChangeStatus{"", core.StatusDetected, "done"} {
		if _, err := s.UpdateStatus(ctx, "change", status, time.Now()); !errors.Is(err, ErrInvalidReviewStatus) {
			t.Fatal(err)
		}
	}
	if _, err := s.UpdateStatus(ctx, "missing", core.StatusReviewing, time.Now()); !errors.Is(err, ErrChangeNotFound) {
		t.Fatal(err)
	}
	if _, err := s.UpdateStatus(ctx, "   ", core.StatusReviewing, time.Now()); !errors.Is(err, ErrInvalidChangeID) {
		t.Fatal(err)
	}
	if _, err := s.UpdateStatus(ctx, "change", core.StatusReviewing, time.Time{}); err == nil {
		t.Fatal("accepted missing timestamp")
	}
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.UpdateStatus(canceledCtx, "change", core.StatusReviewing, time.Now()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	got, _ := s.Get(ctx, "change")
	if !reflect.DeepEqual(got, original) {
		t.Fatal("failed update mutated store")
	}
}

func TestSQLiteChangeStore_ConcurrentReviewUpdates(t *testing.T) {
	ctx := context.Background()
	s := newTestSQLiteChangeStore(t)
	original := newTestChange(t, "change", time.Now().UTC())
	if err := s.Save(ctx, original); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			status := []core.ChangeStatus{core.StatusReviewing, core.StatusExplained, core.StatusDismissed}[i%3]
			if _, err := s.UpdateStatus(ctx, "change", status, time.Now()); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	got, _ := s.Get(ctx, "change")
	if !got.UpdatedAt.After(original.UpdatedAt) || !reflect.DeepEqual(got.Evidence, original.Evidence) || got.CreatedAt != original.CreatedAt {
		t.Fatal("concurrent update damaged record")
	}
}

func TestSQLiteChangeStore_PersistenceAcrossReopen(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "persist.db")
	s1, err := OpenSQLiteChangeStore(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open 1 failed: %v", err)
	}

	c := newTestChange(t, "chg-persist", time.Date(2026, 9, 21, 10, 0, 0, 0, time.UTC))
	if err := s1.Save(ctx, c); err != nil {
		t.Fatal(err)
	}

	// Update status to reviewing
	reviewTime := time.Date(2026, 9, 21, 11, 0, 0, 0, time.UTC)
	updated, err := s1.UpdateStatus(ctx, "chg-persist", core.StatusReviewing, reviewTime)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != core.StatusReviewing {
		t.Fatalf("expected status reviewing, got %v", updated.Status)
	}

	if err := s1.Close(); err != nil {
		t.Fatal(err)
	}

	// Reopen database
	s2, err := OpenSQLiteChangeStore(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open 2 failed: %v", err)
	}
	defer s2.Close()

	reopened, err := s2.Get(ctx, "chg-persist")
	if err != nil {
		t.Fatalf("Get after reopen failed: %v", err)
	}
	if reopened.Status != core.StatusReviewing {
		t.Errorf("expected status %v after reopen, got %v", core.StatusReviewing, reopened.Status)
	}
	if !reopened.UpdatedAt.Equal(updated.UpdatedAt) {
		t.Errorf("expected UpdatedAt %v after reopen, got %v", updated.UpdatedAt, reopened.UpdatedAt)
	}
	if len(reopened.Evidence) != 1 || reopened.Evidence[0].Bytes != 2048 {
		t.Errorf("expected evidence preserved after reopen, got %+v", reopened.Evidence)
	}
}

func TestSQLiteChangeStore_IdempotentUpsertByStableKey(t *testing.T) {
	ctx := context.Background()
	s := newTestSQLiteChangeStore(t)
	c := newTestChange(t, "chg-stable", time.Date(2026, 9, 21, 10, 0, 0, 0, time.UTC))

	if err := s.Save(ctx, c); err != nil {
		t.Fatal(err)
	}

	// Detection retry: same ID, updated summary
	c.Summary = "updated detection finding"
	if err := s.Save(ctx, c); err != nil {
		t.Fatal(err)
	}

	got, err := s.Get(ctx, "chg-stable")
	if err != nil {
		t.Fatal(err)
	}
	if got.Summary != "updated detection finding" {
		t.Fatalf("expected updated summary, got %q", got.Summary)
	}

	list, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("expected exactly 1 record after idempotent upsert, got %d", len(list))
	}
}

func TestSQLiteChangeStore_Cancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	s := newTestSQLiteChangeStore(t)
	c := newTestChange(t, "chg-1", time.Now())

	if err := s.Save(ctx, c); !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled on Save, got %v", err)
	}
	if _, err := s.Get(ctx, "chg-1"); !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled on Get, got %v", err)
	}
	if _, err := s.List(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled on List, got %v", err)
	}
}

func TestSQLiteChangeStore_OpenValidation(t *testing.T) {
	if _, err := OpenSQLiteChangeStore(context.Background(), ""); err == nil {
		t.Error("expected error for empty path")
	}

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := OpenSQLiteChangeStore(canceledCtx, "dummy.db"); !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}
