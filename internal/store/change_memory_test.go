package store

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func newTestChange(t *testing.T, id string, observedAt time.Time) core.BehavioralChange {
	t.Helper()

	evidence := []core.Observation{
		{
			DeviceID:    "laptop-a",
			Destination: "example.com",
			Protocol:    "tcp",
			Bytes:       2048,
			Connections: 3,
			ObservedAt:  observedAt.UTC(),
		},
	}
	change, err := core.NewBehavioralChange(id, "laptop-a", "unusual destination", core.RiskMedium, evidence, observedAt.UTC())
	if err != nil {
		t.Fatalf("NewBehavioralChange returned error: %v", err)
	}
	return change
}

func TestChangeMemoryStore_SaveGetAndList(t *testing.T) {
	ctx := context.Background()
	store := NewChangeMemoryStore()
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

func TestChangeMemoryStore_UpdateNotification(t *testing.T) {
	ctx := context.Background()
	store := NewChangeMemoryStore()
	c := newTestChange(t, "chg-mem-notif", time.Now().UTC())

	if err := store.Save(ctx, c); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	got, err := store.Get(ctx, "chg-mem-notif")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if got.NotificationStatus != core.NotificationNone {
		t.Errorf("expected initial notification status none, got %q", got.NotificationStatus)
	}

	notifiedAt := time.Date(2026, 10, 15, 14, 0, 0, 0, time.UTC)
	updated, err := store.UpdateNotification(ctx, "chg-mem-notif", core.NotificationDelivered, notifiedAt, "")
	if err != nil {
		t.Fatalf("UpdateNotification failed: %v", err)
	}
	if updated.NotificationStatus != core.NotificationDelivered {
		t.Errorf("expected delivered status, got %q", updated.NotificationStatus)
	}
	if !updated.NotifiedAt.Equal(notifiedAt) {
		t.Errorf("expected notifiedAt %v, got %v", notifiedAt, updated.NotifiedAt)
	}

	// Verify persistence in Get and List
	fetched, err := store.Get(ctx, "chg-mem-notif")
	if err != nil {
		t.Fatalf("Get after update failed: %v", err)
	}
	if fetched.NotificationStatus != core.NotificationDelivered {
		t.Errorf("expected persisted delivered status, got %q", fetched.NotificationStatus)
	}

	all, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(all) != 1 || all[0].NotificationStatus != core.NotificationDelivered {
		t.Errorf("unexpected list output: %+v", all)
	}
}

func TestChangeMemoryStore_MissingChange(t *testing.T) {
	ctx := context.Background()
	store := NewChangeMemoryStore()
	_, err := store.Get(ctx, "missing")
	if !errors.Is(err, ErrChangeNotFound) {
		t.Fatalf("expected ErrChangeNotFound, got %v", err)
	}

	_, err = store.Get(ctx, "  ")
	if !errors.Is(err, ErrInvalidChangeID) {
		t.Fatalf("expected ErrInvalidChangeID, got %v", err)
	}
}

func TestChangeMemoryStore_SaveClonesEvidence(t *testing.T) {
	ctx := context.Background()
	store := NewChangeMemoryStore()
	original := newTestChange(t, "chg-1", time.Now())

	if err := store.Save(ctx, original); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	original.Evidence[0].Bytes = 99999

	got, err := store.Get(ctx, "chg-1")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got.Evidence[0].Bytes != 2048 {
		t.Fatalf("expected stored evidence bytes to remain 2048, got %d", got.Evidence[0].Bytes)
	}
}

func TestChangeMemoryStore_GetClonesEvidence(t *testing.T) {
	ctx := context.Background()
	store := NewChangeMemoryStore()
	original := newTestChange(t, "chg-1", time.Now())

	if err := store.Save(ctx, original); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	got1, err := store.Get(ctx, "chg-1")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	got1.Evidence[0].Bytes = 99999

	got2, err := store.Get(ctx, "chg-1")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got2.Evidence[0].Bytes != 2048 {
		t.Fatalf("expected second Get to return 2048 bytes, got %d", got2.Evidence[0].Bytes)
	}
}

func TestChangeMemoryStore_ListClonesEvidence(t *testing.T) {
	ctx := context.Background()
	store := NewChangeMemoryStore()
	original := newTestChange(t, "chg-1", time.Now())

	if err := store.Save(ctx, original); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	changes, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	changes[0].Evidence[0].Bytes = 99999

	got, err := store.Get(ctx, "chg-1")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got.Evidence[0].Bytes != 2048 {
		t.Fatalf("expected stored evidence bytes to remain 2048, got %d", got.Evidence[0].Bytes)
	}
}

func TestChangeMemoryStore_ReplayPreservesEvidenceCopy(t *testing.T) {
	ctx := context.Background()
	for _, source := range []string{"Save", "Get", "List"} {
		t.Run(source, func(t *testing.T) {
			store := NewChangeMemoryStore()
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

			// Explicitly saving the edited record must still replace its evidence.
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

func TestChangeMemoryStore_ReviewUpdatesAndIsolation(t *testing.T) {
	ctx := context.Background()
	s := NewChangeMemoryStore()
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
			t.Fatal("modified non-review fields")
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

func TestChangeMemoryStore_ReviewRejectsInvalidAndCanceledUpdates(t *testing.T) {
	ctx := context.Background()
	s := NewChangeMemoryStore()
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

func TestChangeMemoryStore_ConcurrentReviewUpdates(t *testing.T) {
	ctx := context.Background()
	s := NewChangeMemoryStore()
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

func TestChangeMemoryStore_Cancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	s := NewChangeMemoryStore()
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

func TestChangeMemoryStore_IdempotentUpsert(t *testing.T) {
	ctx := context.Background()
	s := NewChangeMemoryStore()
	c := newTestChange(t, "chg-idemp", time.Date(2026, 9, 21, 10, 0, 0, 0, time.UTC))

	if err := s.Save(ctx, c); err != nil {
		t.Fatal(err)
	}

	// Repeated save with same key (simulating detection retry)
	c.Summary = "updated summary"
	if err := s.Save(ctx, c); err != nil {
		t.Fatal(err)
	}

	got, err := s.Get(ctx, "chg-idemp")
	if err != nil {
		t.Fatal(err)
	}
	if got.Summary != "updated summary" {
		t.Fatalf("expected updated summary, got %q", got.Summary)
	}

	list, _ := s.List(ctx)
	if len(list) != 1 {
		t.Fatalf("expected 1 record after idempotent save, got %d", len(list))
	}
}
