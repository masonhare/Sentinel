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

func TestChangeMemoryStore_MissingChange(t *testing.T) {
	ctx := context.Background()
	_, err := NewChangeMemoryStore().Get(ctx, "missing")
	if !errors.Is(err, ErrChangeNotFound) {
		t.Fatalf("expected ErrChangeNotFound, got %v", err)
	}

	_, err = NewChangeMemoryStore().Get(ctx, "   ")
	if !errors.Is(err, ErrInvalidChangeID) {
		t.Fatalf("expected ErrInvalidChangeID, got %v", err)
	}
}

func TestChangeMemoryStore_ListOrdersByCreationTimeThenID(t *testing.T) {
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
			store := NewChangeMemoryStore()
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

func TestChangeMemoryStore_SaveRejectsWhitespaceRequiredFields(t *testing.T) {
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
			store := NewChangeMemoryStore()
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

func TestChangeMemoryStore_EvidenceIsolation(t *testing.T) {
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
