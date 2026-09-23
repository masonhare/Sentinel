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

func TestObservationMemoryStoreSaveListAndOwnership(t *testing.T) {
	ctx := context.Background()
	s := NewObservationMemoryStore()
	start := time.Date(2026, 9, 22, 9, 0, 0, 0, time.UTC)
	observations := []core.Observation{
		storeObservation("device-a", "z.example", start.Add(2*time.Minute)),
		storeObservation("device-a", "a.example", start.Add(time.Minute)),
		storeObservation("device-b", "other.example", start.Add(time.Minute)),
	}
	if err := s.SaveObservations(ctx, observations); err != nil {
		t.Fatal(err)
	}
	observations[0].Destination = "mutated"
	got, err := s.ListObservations(ctx, "device-a", start, start.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	want := []core.Observation{
		storeObservation("device-a", "a.example", start.Add(time.Minute)),
		storeObservation("device-a", "z.example", start.Add(2*time.Minute)),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	got[0].Destination = "changed"
	again, err := s.ListObservations(ctx, "device-a", start, start.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if again[0].Destination != "a.example" {
		t.Fatal("ListObservations exposed stored data")
	}
}

func TestObservationMemoryStoreValidationAndCancellation(t *testing.T) {
	ctx := context.Background()
	s := NewObservationMemoryStore()
	start := time.Date(2026, 9, 22, 9, 0, 0, 0, time.UTC)
	if err := s.SaveObservations(ctx, nil); err != nil {
		t.Fatal(err)
	}
	invalid := storeObservation("device-a", "example.com", start)
	invalid.Bytes = -1
	if err := s.SaveObservations(ctx, []core.Observation{invalid}); !errors.Is(err, core.ErrInvalidObservation) {
		t.Fatal(err)
	}
	for _, deviceID := range []string{"", " \t"} {
		if _, err := s.ListObservations(ctx, deviceID, start, start.Add(time.Hour)); !errors.Is(err, core.ErrInvalidDeviceID) {
			t.Fatal(err)
		}
	}
	if _, err := s.ListObservations(ctx, "device-a", start, start); !errors.Is(err, core.ErrInvalidObservationWindow) {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := s.SaveObservations(canceled, []core.Observation{storeObservation("device-a", "example.com", start)}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := s.ListObservations(canceled, "device-a", start, start.Add(time.Hour)); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSQLiteObservationPersistenceAndWindowQueries(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "sentinel.db")
	s := openObservationTestStore(t, path)
	start := time.Date(2026, 9, 22, 9, 0, 0, 0, time.UTC)
	observations := []core.Observation{
		storeObservation("device'; --", "start.example", start),
		storeObservation("device'; --", "inside.example", start.Add(30*time.Minute)),
		storeObservation("device'; --", "end.example", start.Add(time.Hour)),
		storeObservation("other", "other.example", start.Add(time.Minute)),
	}
	if err := s.SaveObservations(ctx, observations); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = openObservationTestStore(t, path)
	got, err := s.ListObservations(ctx, "device'; --", start, start.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	want := []core.Observation{observations[0], observations[1]}
	for i := range want {
		want[i].ObservedAt = want[i].ObservedAt.UTC()
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSQLiteObservationValidationCancellationAndErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := OpenSQLiteObservationStore(ctx, " "); err == nil {
		t.Fatal("accepted blank path")
	}
	if _, err := OpenSQLiteObservationStore(ctx, filepath.Join(t.TempDir(), "missing", "db.sqlite")); err == nil {
		t.Fatal("expected invalid path error")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := OpenSQLiteObservationStore(canceled, ":memory:"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	s := openObservationTestStore(t, ":memory:")
	start := time.Date(2026, 9, 22, 9, 0, 0, 0, time.UTC)
	if err := s.SaveObservations(ctx, []core.Observation{storeObservation("device-a", "example.com", start)}); err != nil {
		t.Fatal(err)
	}
	invalid := storeObservation("device-b", "example.com", start)
	invalid.Protocol = ""
	if err := s.SaveObservations(ctx, []core.Observation{invalid}); !errors.Is(err, core.ErrInvalidObservation) {
		t.Fatal(err)
	}
	if _, err := s.ListObservations(ctx, "device-a", start.Add(time.Hour), start); !errors.Is(err, core.ErrInvalidObservationWindow) {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveObservations(ctx, []core.Observation{storeObservation("device-a", "example.com", start)}); err == nil {
		t.Fatal("save on closed store succeeded")
	}
	if _, err := s.ListObservations(ctx, "device-a", start, start.Add(time.Hour)); err == nil {
		t.Fatal("query on closed store succeeded")
	}
}

func TestSQLiteObservationConcurrentAccess(t *testing.T) {
	s := openObservationTestStore(t, filepath.Join(t.TempDir(), "concurrent.db"))
	ctx := context.Background()
	start := time.Date(2026, 9, 22, 9, 0, 0, 0, time.UTC)
	var workers sync.WaitGroup
	for i := 0; i < 12; i++ {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			observation := storeObservation("shared", "example.com", start.Add(time.Duration(i)*time.Minute))
			if err := s.SaveObservations(ctx, []core.Observation{observation}); err != nil {
				t.Error(err)
				return
			}
			if _, err := s.ListObservations(ctx, "shared", start, start.Add(time.Hour)); err != nil {
				t.Error(err)
			}
		}(i)
	}
	workers.Wait()
	got, err := s.ListObservations(ctx, "shared", start, start.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 12 {
		t.Fatalf("got %d observations, want 12", len(got))
	}
}

func openObservationTestStore(t *testing.T, path string) *SQLiteObservationStore {
	t.Helper()
	s, err := OpenSQLiteObservationStore(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func storeObservation(deviceID, destination string, observedAt time.Time) core.Observation {
	return core.Observation{
		DeviceID:    deviceID,
		Destination: destination,
		Protocol:    "https",
		Bytes:       2048,
		Connections: 3,
		ObservedAt:  observedAt,
	}
}
