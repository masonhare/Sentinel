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

func TestObservationMemoryStoreListDevices(t *testing.T) {
	ctx := context.Background()
	s := NewObservationMemoryStore()

	// Empty store returns empty slice (not nil)
	devices, err := s.ListDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if devices == nil || len(devices) != 0 {
		t.Fatalf("expected empty non-nil slice, got %+v", devices)
	}

	start := time.Date(2026, 9, 22, 9, 0, 0, 0, time.UTC)
	observations := []core.Observation{
		{
			DeviceID:    "device-b",
			Destination: "b.example",
			Protocol:    "https",
			Bytes:       1000,
			Connections: 5,
			ObservedAt:  start.Add(10 * time.Minute),
		},
		{
			DeviceID:    "device-a",
			Destination: "a1.example",
			Protocol:    "https",
			Bytes:       500,
			Connections: 2,
			ObservedAt:  start.Add(5 * time.Minute),
		},
		{
			DeviceID:    "device-a",
			Destination: "a2.example",
			Protocol:    "dns",
			Bytes:       1500,
			Connections: 3,
			ObservedAt:  start.Add(20 * time.Minute),
		},
	}
	if err := s.SaveObservations(ctx, observations); err != nil {
		t.Fatal(err)
	}

	devices, err = s.ListDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Fatalf("expected 2 devices, got %d", len(devices))
	}

	// Verify sorting and aggregation
	if devices[0].DeviceID != "device-a" {
		t.Fatalf("expected device-a first, got %s", devices[0].DeviceID)
	}
	if devices[0].TotalBytes != 2000 {
		t.Fatalf("expected 2000 total bytes for device-a, got %d", devices[0].TotalBytes)
	}
	if devices[0].TotalConnections != 5 {
		t.Fatalf("expected 5 total connections for device-a, got %d", devices[0].TotalConnections)
	}
	if !devices[0].LastSeen.Equal(start.Add(20 * time.Minute)) {
		t.Fatalf("expected device-a last seen at 20 min, got %v", devices[0].LastSeen)
	}

	if devices[1].DeviceID != "device-b" {
		t.Fatalf("expected device-b second, got %s", devices[1].DeviceID)
	}
	if devices[1].TotalBytes != 1000 {
		t.Fatalf("expected 1000 total bytes for device-b, got %d", devices[1].TotalBytes)
	}
	if devices[1].TotalConnections != 5 {
		t.Fatalf("expected 5 total connections for device-b, got %d", devices[1].TotalConnections)
	}
	if !devices[1].LastSeen.Equal(start.Add(10 * time.Minute)) {
		t.Fatalf("expected device-b last seen at 10 min, got %v", devices[1].LastSeen)
	}

	// Context cancellation check
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.ListDevices(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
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

func TestSQLiteObservationStoreListDevices(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "devices.db")
	s := openObservationTestStore(t, path)

	// Empty store returns empty slice (not nil)
	devices, err := s.ListDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if devices == nil || len(devices) != 0 {
		t.Fatalf("expected empty non-nil slice, got %+v", devices)
	}

	start := time.Date(2026, 9, 22, 9, 0, 0, 0, time.UTC)
	observations := []core.Observation{
		{
			DeviceID:    "device-b",
			Destination: "b.example",
			Protocol:    "https",
			Bytes:       3000,
			Connections: 7,
			ObservedAt:  start.Add(15 * time.Minute),
		},
		{
			DeviceID:    "device-a",
			Destination: "a1.example",
			Protocol:    "https",
			Bytes:       1200,
			Connections: 4,
			ObservedAt:  start.Add(5 * time.Minute),
		},
		{
			DeviceID:    "device-a",
			Destination: "a2.example",
			Protocol:    "dns",
			Bytes:       800,
			Connections: 2,
			ObservedAt:  start.Add(25 * time.Minute),
		},
	}
	if err := s.SaveObservations(ctx, observations); err != nil {
		t.Fatal(err)
	}

	// Close and reopen to verify SQLite persistence of aggregations
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = openObservationTestStore(t, path)

	devices, err = s.ListDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Fatalf("expected 2 devices, got %d", len(devices))
	}

	if devices[0].DeviceID != "device-a" {
		t.Fatalf("expected device-a first, got %s", devices[0].DeviceID)
	}
	if devices[0].TotalBytes != 2000 {
		t.Fatalf("expected 2000 total bytes for device-a, got %d", devices[0].TotalBytes)
	}
	if devices[0].TotalConnections != 6 {
		t.Fatalf("expected 6 total connections for device-a, got %d", devices[0].TotalConnections)
	}
	if !devices[0].LastSeen.Equal(start.Add(25 * time.Minute)) {
		t.Fatalf("expected device-a last seen at 25 min, got %v", devices[0].LastSeen)
	}

	if devices[1].DeviceID != "device-b" {
		t.Fatalf("expected device-b second, got %s", devices[1].DeviceID)
	}
	if devices[1].TotalBytes != 3000 {
		t.Fatalf("expected 3000 total bytes for device-b, got %d", devices[1].TotalBytes)
	}
	if devices[1].TotalConnections != 7 {
		t.Fatalf("expected 7 total connections for device-b, got %d", devices[1].TotalConnections)
	}
	if !devices[1].LastSeen.Equal(start.Add(15 * time.Minute)) {
		t.Fatalf("expected device-b last seen at 15 min, got %v", devices[1].LastSeen)
	}

	// Context cancellation check
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.ListDevices(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	// Query on closed store
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ListDevices(ctx); err == nil {
		t.Fatal("expected error querying devices on closed store")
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
