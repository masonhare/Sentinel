package store

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func baselineSample(id string) core.BaselineSnapshot {
	start := time.Date(2026, 9, 21, 0, 0, 0, 123, time.UTC)
	return core.BaselineSnapshot{DeviceID: id, LearnedFrom: start, LearnedUntil: start.Add(24 * time.Hour),
		BuiltAt: start.Add(25 * time.Hour), MeasurementWindow: time.Hour,
		NormalDestinations: []string{"example.com"}, NormalVolume: core.ByteRange{Min: 10, Max: 100},
		NormalConnections: core.ConnectionRange{Min: 1, Max: 5},
		NormalActivity:    []core.DailyActivityWindow{{Start: 9 * time.Hour, End: 10 * time.Hour}},
	}
}

func openBaselineTestStore(t *testing.T, path string) *SQLiteBaselineStore {
	t.Helper()
	s, err := OpenSQLiteBaselineStore(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestSQLiteBaselinePersistenceAndReplacement(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "sentinel.db")
	s := openBaselineTestStore(t, path)
	want := baselineSample("device'; --") // ID is data, not SQL.
	if err := s.Save(ctx, want); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = openBaselineTestStore(t, path)
	got, err := s.GetCurrent(ctx, want.DeviceID)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("reopened baseline = %+v, error = %v", got, err)
	}
	other := baselineSample("other")
	if err := s.Save(ctx, other); err != nil {
		t.Fatal(err)
	}
	want.BuiltAt = want.BuiltAt.Add(-time.Hour)
	want.NormalVolume.Max = 200
	if err := s.Save(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetCurrent(ctx, want.DeviceID)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("last save with older BuiltAt not applied", err)
	}
	got, err = s.GetCurrent(ctx, other.DeviceID)
	if err != nil || !reflect.DeepEqual(got, other) {
		t.Fatal("replacement affected another device", err)
	}
}

func TestSQLiteBaselineValidationOwnershipAndCancellation(t *testing.T) {
	ctx := context.Background()
	s := openBaselineTestStore(t, ":memory:")
	original := baselineSample("device")
	if err := s.Save(ctx, original); err != nil {
		t.Fatal(err)
	}
	original.NormalDestinations[0] = "changed"
	original.NormalActivity[0].Start = 0
	got, err := s.GetCurrent(ctx, "device")
	if err != nil || !reflect.DeepEqual(got, baselineSample("device")) {
		t.Fatal("Save retained caller data", err)
	}
	got.NormalDestinations[0] = "modified read"
	got.NormalActivity[0].End = 24 * time.Hour
	invalid := baselineSample("device")
	invalid.NormalVolume.Min = -1
	if err := s.Save(ctx, invalid); !errors.Is(err, core.ErrInvalidBaseline) {
		t.Fatal("invalid save:", err)
	}
	for _, id := range []string{"", " \t\n"} {
		b, err := s.GetCurrent(ctx, id)
		if !errors.Is(err, core.ErrInvalidDeviceID) || !reflect.DeepEqual(b, core.BaselineSnapshot{}) {
			t.Fatal("invalid ID:", err)
		}
	}
	for _, id := range []string{"missing", "Device", " device "} {
		b, err := s.GetCurrent(ctx, id)
		if !errors.Is(err, core.ErrBaselineNotFound) || !reflect.DeepEqual(b, core.BaselineSnapshot{}) {
			t.Fatal("missing ID:", err)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	expired, finish := context.WithDeadline(ctx, time.Now().Add(-time.Second))
	defer finish()
	for _, stopped := range []context.Context{canceled, expired} {
		if err := s.Save(stopped, baselineSample("new")); !errors.Is(err, stopped.Err()) {
			t.Fatal("Save cancellation:", err)
		}
		b, err := s.GetCurrent(stopped, "device")
		if !errors.Is(err, stopped.Err()) || !reflect.DeepEqual(b, core.BaselineSnapshot{}) {
			t.Fatal("Get cancellation:", err)
		}
	}
	if _, err := s.GetCurrent(ctx, "new"); !errors.Is(err, core.ErrBaselineNotFound) {
		t.Fatal("canceled save wrote data")
	}
	got, err = s.GetCurrent(ctx, "device")
	if err != nil || !reflect.DeepEqual(got, baselineSample("device")) {
		t.Fatal("stored data changed unexpectedly", err)
	}
}

func TestSQLiteBaselineConcurrentAccess(t *testing.T) {
	s := openBaselineTestStore(t, filepath.Join(t.TempDir(), "concurrent.db"))
	ctx := context.Background()
	var workers sync.WaitGroup
	for i := 0; i < 12; i++ {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			b := baselineSample(fmt.Sprintf("device-%d", i))
			if err := s.Save(ctx, b); err != nil {
				t.Error(err)
				return
			}
			if got, err := s.GetCurrent(ctx, b.DeviceID); err != nil || !reflect.DeepEqual(got, b) {
				t.Errorf("concurrent round trip: %v", err)
			}
			b.DeviceID = "shared"
			b.NormalVolume.Max = int64(100 + i)
			if err := s.Save(ctx, b); err != nil {
				t.Error(err)
			}
		}(i)
	}
	workers.Wait()
	got, err := s.GetCurrent(ctx, "shared")
	if err != nil || got.Validate() != nil || got.NormalVolume.Max < 100 || got.NormalVolume.Max > 111 {
		t.Fatal("invalid concurrent replacement", got, err)
	}
}

func TestSQLiteBaselineStorageErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := OpenSQLiteBaselineStore(ctx, " "); err == nil {
		t.Fatal("accepted blank path")
	}
	if _, err := OpenSQLiteBaselineStore(ctx, filepath.Join(t.TempDir(), "missing", "db.sqlite")); err == nil {
		t.Fatal("expected invalid path error")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := OpenSQLiteBaselineStore(canceled, ":memory:"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	s := openBaselineTestStore(t, ":memory:")
	if err := s.Save(ctx, baselineSample("device")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE baseline_snapshots SET snapshot_json = 'broken'`); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetCurrent(ctx, "device")
	if err == nil || errors.Is(err, core.ErrBaselineNotFound) || !reflect.DeepEqual(got, core.BaselineSnapshot{}) {
		t.Fatal("corrupt data not reported", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(ctx, baselineSample("device")); err == nil {
		t.Fatal("save on closed store succeeded")
	}
	got, err = s.GetCurrent(ctx, "device")
	if err == nil || errors.Is(err, core.ErrBaselineNotFound) || !reflect.DeepEqual(got, core.BaselineSnapshot{}) {
		t.Fatal("closed store error hidden", err)
	}
}
