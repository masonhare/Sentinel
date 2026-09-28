package store

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func validTestSnapshot(deviceID string) core.BaselineSnapshot {
	baseTime := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	return core.BaselineSnapshot{
		DeviceID:           deviceID,
		LearnedFrom:        baseTime,
		LearnedUntil:       baseTime.Add(time.Hour),
		BuiltAt:            baseTime.Add(time.Hour),
		MeasurementWindow:  time.Hour,
		NormalDestinations: []string{"example.com", "api.example.com"},
		NormalVolume:       core.ByteRange{Min: 100, Max: 5000},
		NormalConnections:  core.ConnectionRange{Min: 1, Max: 20},
		NormalActivity: []core.DailyActivityWindow{
			{Start: 9 * time.Hour, End: 17 * time.Hour},
		},
	}
}

func TestBaselineMemoryStore_SaveAndGet(t *testing.T) {
	ctx := context.Background()
	store := NewBaselineMemoryStore()

	snap := validTestSnapshot("device-1")
	if err := store.Save(ctx, snap); err != nil {
		t.Fatalf("unexpected save error: %v", err)
	}

	got, err := store.GetCurrent(ctx, "device-1")
	if err != nil {
		t.Fatalf("unexpected get error: %v", err)
	}
	if got.DeviceID != "device-1" {
		t.Errorf("got device %q, want %q", got.DeviceID, "device-1")
	}
	if len(got.NormalDestinations) != len(snap.NormalDestinations) {
		t.Errorf("got %d destinations, want %d", len(got.NormalDestinations), len(snap.NormalDestinations))
	}
}

func TestBaselineMemoryStore_DataIsolation(t *testing.T) {
	ctx := context.Background()
	store := NewBaselineMemoryStore()

	snap := validTestSnapshot("device-1")
	if err := store.Save(ctx, snap); err != nil {
		t.Fatal(err)
	}

	// Mutate original slice
	snap.NormalDestinations[0] = "mutated.com"
	snap.NormalActivity[0].End = 20 * time.Hour

	got, err := store.GetCurrent(ctx, "device-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.NormalDestinations[0] == "mutated.com" {
		t.Error("store data mutated by changes to caller's original snapshot")
	}

	// Mutate retrieved slice
	got.NormalDestinations[0] = "mutated-again.com"
	got2, err := store.GetCurrent(ctx, "device-1")
	if err != nil {
		t.Fatal(err)
	}
	if got2.NormalDestinations[0] == "mutated-again.com" {
		t.Error("store data mutated by changes to retrieved snapshot")
	}
}

func TestBaselineMemoryStore_ValidationAndErrors(t *testing.T) {
	ctx := context.Background()
	store := NewBaselineMemoryStore()

	// Invalid snapshot
	invalid := core.BaselineSnapshot{DeviceID: ""}
	err := store.Save(ctx, invalid)
	if !errors.Is(err, core.ErrInvalidBaseline) {
		t.Errorf("expected ErrInvalidBaseline, got %v", err)
	}

	// Invalid device ID lookup
	_, err = store.GetCurrent(ctx, "")
	if !errors.Is(err, core.ErrInvalidDeviceID) {
		t.Errorf("expected ErrInvalidDeviceID, got %v", err)
	}
	_, err = store.GetCurrent(ctx, "   ")
	if !errors.Is(err, core.ErrInvalidDeviceID) {
		t.Errorf("expected ErrInvalidDeviceID, got %v", err)
	}

	// Missing device
	_, err = store.GetCurrent(ctx, "nonexistent")
	if !errors.Is(err, core.ErrBaselineNotFound) {
		t.Errorf("expected ErrBaselineNotFound, got %v", err)
	}
}

func TestBaselineMemoryStore_Cancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	store := NewBaselineMemoryStore()
	snap := validTestSnapshot("device-1")

	if err := store.Save(ctx, snap); !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
	if _, err := store.GetCurrent(ctx, "device-1"); !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

func TestBaselineMemoryStore_Concurrency(t *testing.T) {
	ctx := context.Background()
	store := NewBaselineMemoryStore()
	snap := validTestSnapshot("device-1")
	if err := store.Save(ctx, snap); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func(idx int) {
			defer wg.Done()
			s := validTestSnapshot("device-1")
			s.NormalVolume.Max = int64(5000 + idx)
			_ = store.Save(ctx, s)
		}(i)
		go func() {
			defer wg.Done()
			_, _ = store.GetCurrent(ctx, "device-1")
		}()
	}
	wg.Wait()
}
