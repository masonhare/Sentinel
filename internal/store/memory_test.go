package store

import (
	"errors"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func TestChangeStoreSaveGetAndList(t *testing.T) {
	store := NewChangeStore()
	first := newChange(t, "chg-1", time.Now().Add(-time.Minute))
	second := newChange(t, "chg-2", time.Now())

	if err := store.Save(second); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}
	if err := store.Save(first); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	got, err := store.Get("chg-2")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got.ID != "chg-2" {
		t.Fatalf("expected chg-2, got %q", got.ID)
	}

	changes := store.List()
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes, got %d", len(changes))
	}
	if changes[0].ID != "chg-1" {
		t.Fatalf("expected changes sorted by creation time, got %q first", changes[0].ID)
	}
}

func TestChangeStoreMissingChange(t *testing.T) {
	_, err := NewChangeStore().Get("missing")
	if !errors.Is(err, ErrChangeNotFound) {
		t.Fatalf("expected ErrChangeNotFound, got %v", err)
	}
}

func TestChangeStoreListOrdersByCreationTimeThenID(t *testing.T) {
	timestamp := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)
	changes := []core.BehavioralChange{
		newChange(t, "z-earlier", timestamp.Add(-time.Minute)),
		newChange(t, "chg-a", timestamp),
		newChange(t, "chg-b", timestamp),
		newChange(t, "chg-c", timestamp),
		newChange(t, "a-later", timestamp.Add(time.Minute)),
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
			store := NewChangeStore()
			for _, index := range tt.order {
				if err := store.Save(changes[index]); err != nil {
					t.Fatalf("Save returned error: %v", err)
				}
			}
			got := store.List()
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

func TestChangeStoreSaveRejectsWhitespaceRequiredFields(t *testing.T) {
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
			store := NewChangeStore()
			change := newChange(t, "chg-1", time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC))
			field.set(&change)
			if err := store.Save(change); err == nil {
				t.Error("Save accepted whitespace-only " + field.name)
			}
			if len(store.List()) != 0 {
				t.Error("rejected change should not be stored")
			}
		})
	}
}

func TestChangeStoreEvidenceIsolation(t *testing.T) {
	for _, source := range []string{"Save", "Get", "List"} {
		t.Run(source, func(t *testing.T) {
			store := NewChangeStore()
			original := newChange(t, "chg-1", time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC))
			if err := store.Save(original); err != nil {
				t.Fatal(err)
			}
			editable := original
			switch source {
			case "Get":
				var err error
				editable, err = store.Get(original.ID)
				if err != nil {
					t.Fatal(err)
				}
			case "List":
				listed := store.List()
				if len(listed) != 1 {
					t.Fatalf("expected one change, got %d", len(listed))
				}
				editable = listed[0]
			}
			editable.Evidence[0].Bytes = 0
			stored, err := store.Get(original.ID)
			if err != nil {
				t.Fatal(err)
			}
			if stored.Evidence[0].Bytes != 2048 {
				t.Fatalf("editing %s evidence changed stored bytes to %d", source, stored.Evidence[0].Bytes)
			}

			// Explicitly saving the edited record must still replace its evidence.
			if err := store.Save(editable); err != nil {
				t.Fatal(err)
			}
			editable.Evidence[0].Bytes = 999
			updated, err := store.Get(original.ID)
			if err != nil {
				t.Fatal(err)
			}
			if updated.Evidence[0].Bytes != 0 {
				t.Fatalf("expected explicitly saved bytes 0, got %d", updated.Evidence[0].Bytes)
			}
			if len(store.List()) != 1 {
				t.Fatal("updating a change should not add another record")
			}
		})
	}
}

func newChange(t *testing.T, id string, observedAt time.Time) core.BehavioralChange {
	t.Helper()

	evidence := []core.Observation{
		{
			DeviceID:    "laptop-a",
			Destination: "example.com",
			Protocol:    "tcp",
			Bytes:       2048,
			Connections: 3,
			ObservedAt:  observedAt,
		},
	}
	change, err := core.NewBehavioralChange(id, "laptop-a", "unusual destination", core.RiskMedium, evidence, observedAt)
	if err != nil {
		t.Fatalf("NewBehavioralChange returned error: %v", err)
	}
	return change
}
