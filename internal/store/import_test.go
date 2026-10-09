package store

import (
	"context"
	"path/filepath"
	"project-sentinel/internal/core"
	"testing"
	"time"
)

func TestCaptureImportReplay(t *testing.T) {
	ctx := context.Background()
	for _, mode := range []string{"memory", "sqlite"} {
		t.Run(mode, func(t *testing.T) {
			var s core.ObservationStore = NewObservationMemoryStore()
			path := filepath.Join(t.TempDir(), "capture.db")
			if mode == "sqlite" {
				db, err := OpenSQLiteObservationStore(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				s = db
			}
			obs := core.Observation{DeviceID: "a", Destination: "example.net", Protocol: "https", Bytes: 42, Connections: 1, ObservedAt: time.Date(2026, 10, 8, 9, 0, 0, 0, time.UTC)}
			batch := []core.Observation{obs, obs}
			save := func() {
				t.Helper()
				if err := s.(core.ImportObservationStore).SaveImportedObservations(ctx, batch); err != nil {
					t.Fatal(err)
				}
			}
			save()
			save()
			if mode == "sqlite" {
				s.(*SQLiteObservationStore).Close()
				db, err := OpenSQLiteObservationStore(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				s = db
				defer db.Close()
				save()
			}
			devices, err := s.ListDevices(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(devices) != 1 || devices[0].TotalBytes != 84 || devices[0].TotalConnections != 2 {
				t.Fatalf("replay or multiplicity wrong: %+v", devices)
			}
			// A failed batch must not poison a later valid retry.
			batch[0].Bytes = -1
			if err := s.(core.ImportObservationStore).SaveImportedObservations(ctx, batch); err == nil {
				t.Fatal("accepted invalid batch")
			}
			batch[0].Bytes = 43
			save()
			devices, err = s.ListDevices(ctx)
			if err != nil || devices[0].TotalBytes != 169 {
				t.Fatalf("new batch not stored: %+v %v", devices, err)
			}
		})
	}
}
