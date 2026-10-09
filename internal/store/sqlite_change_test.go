package store

import (
	"context"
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

	_, err = store.Get(ctx, "   ")
	if !errors.Is(err, ErrInvalidChangeID) {
		t.Fatalf("expected ErrInvalidChangeID, got %v", err)
	}
}

func TestSQLiteChangeStore_ListOrdersByCreationTimeThenID(t *testing.T) {
	ctx := context.Background()
	timestamp := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)
	changes := []core.BehavioralChange{
		newTestChange(t, "z-earlier", timestamp.Add(-time.Minute)),
		newTestChange(t, "chg-a", timestamp),
		newTestChange(t, "chg-b", timestamp),
		newTestChange(t, "chg-c", timestamp),
		newTestChange(t, "a-later", timestamp.Add(time.Minute)),
	}
	want := []string{"z-earlier", "chg-a", "chg-b", "chg-c", "a-later"}
	tests := []struct {
		name  string
		order []int
	}{
		{"forward", []int{0, 1, 2, 3, 4}},
		{"reverse", []int{4, 3, 2, 1, 0}},
		{"mixed", []int{2, 4, 3, 0, 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestSQLiteChangeStore(t)
			for _, index := range tt.order {
				if err := store.Save(ctx, changes[index]); err != nil {
					t.Fatalf("Save returned error: %v", err)
				}
			}
			got, err := store.List(ctx)
			if err != nil {
				t.Fatalf("List error: %v", err)
			}
			if len(got) != len(want) {
				t.Fatalf("expected %d changes, got %d", len(want), len(got))
			}
			for i, id := range want {
				if got[i].ID != id {
					t.Errorf("List()[%d].ID = %q, want %q", i, got[i].ID, id)
				}
			}
		})
	}
}

func TestSQLiteChangeStore_SaveRejectsWhitespaceRequiredFields(t *testing.T) {
	ctx := context.Background()
	fields := []struct {
		name string
		set  func(*core.BehavioralChange)
	}{
		{"ID", func(c *core.BehavioralChange) { c.ID = " \t\n " }},
		{"DeviceID", func(c *core.BehavioralChange) { c.DeviceID = " \t\n " }},
		{"Summary", func(c *core.BehavioralChange) { c.Summary = " \t\n " }},
	}
	for _, field := range fields {
		t.Run(field.name, func(t *testing.T) {
			store := newTestSQLiteChangeStore(t)
			change := newTestChange(t, "chg-1", time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC))
			field.set(&change)
			if err := store.Save(ctx, change); err == nil {
				t.Error("Save accepted whitespace-only " + field.name)
			}
			list, _ := store.List(ctx)
			if len(list) != 0 {
				t.Error("rejected change should not be stored")
			}
		})
	}
}

func TestSQLiteChangeStore_EvidenceOwnershipAndIsolation(t *testing.T) {
	ctx := context.Background()
	for _, source := range []string{"Save", "Get", "List"} {
		t.Run(source, func(t *testing.T) {
			store := newTestSQLiteChangeStore(t)
			original := newTestChange(t, "chg-1", time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC))
			if err := store.Save(ctx, original); err != nil {
				t.Fatal(err)
			}
			editable := original
			switch source {
			case "Get":
				var err error
				editable, err = store.Get(ctx, original.ID)
				if err != nil {
					t.Fatal(err)
				}
			case "List":
				listed, err := store.List(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if len(listed) != 1 {
					t.Fatalf("expected one change, got %d", len(listed))
				}
				editable = listed[0]
			}
			editable.Evidence[0].Bytes = 0
			stored, err := store.Get(ctx, original.ID)
			if err != nil {
				t.Fatal(err)
			}
			if stored.Evidence[0].Bytes != 2048 {
				t.Fatalf("editing %s evidence changed stored bytes to %d", source, stored.Evidence[0].Bytes)
			}

			// Explicitly saving the edited record must replace its evidence.
			if err := store.Save(ctx, editable); err != nil {
				t.Fatal(err)
			}
			editable.Evidence[0].Bytes = 999
			updated, err := store.Get(ctx, original.ID)
			if err != nil {
				t.Fatal(err)
			}
			if updated.Evidence[0].Bytes != 0 {
				t.Fatalf("expected explicitly saved bytes 0, got %d", updated.Evidence[0].Bytes)
			}
			list, _ := store.List(ctx)
			if len(list) != 1 {
				t.Fatal("updating a change should not add another record")
			}
		})
	}
}

func TestSQLiteChangeStore_ReviewUpdatesAndAuditTime(t *testing.T) {
	ctx := context.Background()
	s := newTestSQLiteChangeStore(t)
	now := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)
	original := newTestChange(t, "change", now)
	if err := s.Save(ctx, original); err != nil {
		t.Fatal(err)
	}
	for _, status := range []core.ChangeStatus{core.StatusReviewing, core.StatusExplained, core.StatusReviewing, core.StatusDismissed} {
		before, _ := s.Get(ctx, "change")
		got, err := s.UpdateStatus(ctx, "change", status, now.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != status || !got.UpdatedAt.After(before.UpdatedAt) || got.UpdatedAt.Location() != time.UTC {
			t.Fatal("incorrect status/audit time", got)
		}
		want := original
		want.Status, want.UpdatedAt = got.Status, got.UpdatedAt
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("modified non-review fields:\ngot  %+v\nwant %+v", got, want)
		}
		got.Evidence[0].Bytes = -1
		stored, _ := s.Get(ctx, "change")
		if stored.Evidence[0].Bytes != original.Evidence[0].Bytes {
			t.Fatal("evidence alias")
		}
		again, err := s.UpdateStatus(ctx, "change", status, now.Add(2*time.Hour))
		if err != nil || !reflect.DeepEqual(stored, again) {
			t.Fatal("same status changed audit time")
		}
	}
}

func TestSQLiteChangeStore_ReviewRejectsInvalidAndCanceledUpdates(t *testing.T) {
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
		t.Fatalf("expected updated detection finding, got %q", got.Summary)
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
