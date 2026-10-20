package app

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/learning"
	"project-sentinel/internal/store"
	"testing"
	"time"
)

func TestNetworkResetClearsMemoryAndSQLiteAndPersistsBoundary(t *testing.T) {
	for _, disk := range []bool{false, true} {
		t.Run(map[bool]string{false: "memory", true: "sqlite"}[disk], func(t *testing.T) {
			ctx := context.Background()
			cfg := config.Config{ServiceName: "test"}
			if disk {
				cfg.DatabasePath = filepath.Join(t.TempDir(), "network.db")
			}
			a, err := New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			live, err := learning.New(ctx, cfg.DatabasePath, a.observationStore, a.baselineStore)
			if err != nil {
				t.Fatal(err)
			}
			defer live.Close()
			a.liveLearning = live
			now := time.Date(2026, 10, 19, 12, 0, 0, 500000000, time.UTC)
			old := core.Observation{DeviceID: "192.168.1.5", Destination: "peer", Protocol: "tcp", Bytes: 100, Connections: 1, ObservedAt: now.Add(-time.Second)}
			imports := a.observationStore.(core.ImportObservationStore)
			if err = imports.SaveImportedObservations(ctx, []core.Observation{old}); err != nil {
				t.Fatal(err)
			}
			baseline := core.BaselineSnapshot{DeviceID: old.DeviceID, LearnedFrom: now.Add(-time.Hour), LearnedUntil: now, BuiltAt: now, MeasurementWindow: time.Minute}
			if err = a.baselineStore.Save(ctx, baseline); err != nil {
				t.Fatal(err)
			}
			finding, _ := core.NewBehavioralChange("old", old.DeviceID, "finding", core.RiskMedium, []core.Observation{old}, now)
			if err = a.changeStore.Save(ctx, finding); err != nil {
				t.Fatal(err)
			}
			notes, reviewer := "old investigation", "operator"
			if _, err = a.changeStore.UpdateReview(ctx, "old", core.ReviewUpdate{Notes: &notes, ReviewedBy: &reviewer}, now); err != nil {
				t.Fatal(err)
			}
			live.Identity(old.DeviceID, "00:11:22:33:44:55", now)
			live.Hostname(old.DeviceID, "old.local", "mdns-query", now)
			if err = live.Heartbeat(ctx, "capture", now); err != nil {
				t.Fatal(err)
			}
			if err = live.Start(ctx, "demo", now); err != nil {
				t.Fatal(err)
			}
			boundary, err := a.ResetNetwork(ctx, now)
			if err != nil {
				t.Fatal(err)
			}
			if !boundary.Equal(now.Truncate(time.Second).Add(time.Second)) {
				t.Fatal(boundary)
			}
			ids, err := a.observationStore.ListDevices(ctx)
			if err != nil || len(ids) != 0 {
				t.Fatal("old inventory survived", ids, err)
			}
			if _, err = a.baselineStore.GetCurrent(ctx, old.DeviceID); !errors.Is(err, core.ErrBaselineNotFound) {
				t.Fatal(err)
			}
			findings, _ := a.changeStore.List(ctx)
			if len(findings) != 0 {
				t.Fatal("old review survived")
			}
			if len(live.DeviceProfiles()) != 0 {
				t.Fatal("device metadata survived")
			}
			status, err := live.Status(ctx, boundary)
			if err != nil || len(status.Versions) != 0 || status.Phase != "untrained" {
				t.Fatal("learning did not reset", status, err)
			}
			live.Identity(old.DeviceID, "00:11:22:33:44:55", now)
			live.Hostname(old.DeviceID, "old.local", "mdns-query", now)
			if err = live.Enrich(ctx, discovery.Evidence{IP: old.DeviceID, Name: "stale", Checked: now}); err != nil {
				t.Fatal(err)
			}
			if len(live.DeviceProfiles()) != 0 {
				t.Fatal("inflight pre-reset metadata came back")
			}
			fresh := old
			fresh.Bytes = 7
			fresh.ObservedAt = boundary
			filtered := a.freshObservations([]core.Observation{old, fresh})
			if len(filtered) != 1 || filtered[0].Bytes != 7 {
				t.Fatal("buffered history leaked", filtered)
			}
			if err = a.observationStore.SaveObservations(ctx, filtered); err != nil {
				t.Fatal(err)
			}
			if disk {
				db, err := sql.Open("sqlite", cfg.DatabasePath)
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				var count int
				if err = db.QueryRow("SELECT count(*) FROM imported_batches").Scan(&count); err != nil || count != 0 {
					t.Fatal("import history survived", count, err)
				}
				reopened, err := learning.New(ctx, cfg.DatabasePath, a.observationStore, a.baselineStore)
				if err != nil {
					t.Fatal(err)
				}
				defer reopened.Close()
				if !reopened.ResetAfter().Equal(boundary) {
					t.Fatal("reset cutoff lost on restart")
				}
			}
		})
	}
}

func TestResetRejectsUnavailableAndCanceled(t *testing.T) {
	a, err := New(config.Config{ServiceName: "test"})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if _, err = a.ResetNetwork(context.Background(), time.Now()); !errors.Is(err, ErrResetUnavailable) {
		t.Fatal(err)
	}
	live, _ := learning.New(context.Background(), "", store.NewObservationMemoryStore(), store.NewBaselineMemoryStore())
	defer live.Close()
	a.liveLearning = live
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = a.ResetNetwork(ctx, time.Now()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSQLiteResetRollsBackAllDeletesOnFailure(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "rollback.db")
	a, err := New(config.Config{ServiceName: "test", DatabasePath: path})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	live, err := learning.New(ctx, path, a.observationStore, a.baselineStore)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	a.liveLearning = live
	now := time.Now().UTC()
	o := core.Observation{DeviceID: "old", Destination: "peer", Protocol: "tcp", Bytes: 10, Connections: 1, ObservedAt: now.Add(-time.Second)}
	if err = a.observationStore.SaveObservations(ctx, []core.Observation{o}); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("CREATE TRIGGER reject_reset BEFORE DELETE ON observations BEGIN SELECT RAISE(ABORT, 'test failure'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.ResetNetwork(ctx, now); err == nil {
		t.Fatal("failed deletion reported success")
	}
	ids, err := a.observationStore.ListDevices(ctx)
	if err != nil || len(ids) != 1 || !live.ResetAfter().IsZero() {
		t.Fatal("failed reset changed network state", ids, err)
	}
}
