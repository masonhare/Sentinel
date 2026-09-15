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
