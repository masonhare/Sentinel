package app_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/app"
	"project-sentinel/internal/collect"
	"project-sentinel/internal/store"
)

func TestDatabaseDefaultsToMemory(t *testing.T) {
	a := newTestApp(t, testConfig())
	if _, ok := a.ObservationStore().(*store.ObservationMemoryStore); !ok {
		t.Fatal("expected memory observations")
	}
	if _, ok := a.BaselineStore().(*store.BaselineMemoryStore); !ok {
		t.Fatal("expected memory baselines")
	}
}

func TestConfiguredDatabasePersistsAndCloses(t *testing.T) {
	cfg := testConfig()
	cfg.DatabasePath = filepath.Join(t.TempDir(), "sentinel.db")
	a := newTestApp(t, cfg, app.WithCollector(collect.NewFixtureCollector(collect.NormalEvaluationScenario().Observations)))
	if _, ok := a.ObservationStore().(*store.SQLiteObservationStore); !ok {
		t.Fatal("expected SQLite observations")
	}
	if _, ok := a.BaselineStore().(*store.SQLiteBaselineStore); !ok {
		t.Fatal("expected SQLite baselines")
	}
	ctx := context.Background()
	if _, err := a.SeedNormalBaselines(ctx); err != nil {
		t.Fatal(err)
	}
	observations, err := a.Ingest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	start := observations[0].ObservedAt.Truncate(time.Hour)
	if _, err := a.ObservationStore().ListObservations(ctx, "laptop-a", start, start.Add(time.Hour)); err == nil {
		t.Fatal("observation database remained open")
	}
	if _, err := a.BaselineStore().GetCurrent(ctx, "laptop-a"); err == nil {
		t.Fatal("baseline database remained open")
	}
	reopened := newTestApp(t, cfg)
	got, err := reopened.ObservationStore().ListObservations(ctx, "laptop-a", start, start.Add(time.Hour))
	if err != nil || len(got) != 2 {
		t.Fatalf("observations after reopen: %v, %v", got, err)
	}
	if _, err := reopened.BaselineStore().GetCurrent(ctx, "laptop-a"); err != nil {
		t.Fatal(err)
	}
}

func TestConfiguredDatabaseFailureReturnsNoApp(t *testing.T) {
	for _, name := range []string{"missing-parent", "directory", "invalid-database"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			cfg := testConfig()
			switch name {
			case "missing-parent":
				cfg.DatabasePath = filepath.Join(dir, "missing", "sentinel.db")
			case "directory":
				cfg.DatabasePath = dir
			case "invalid-database":
				cfg.DatabasePath = filepath.Join(dir, "bad.db")
				if err := os.WriteFile(cfg.DatabasePath, []byte(strings.Repeat("not SQLite", 100)), 0600); err != nil {
					t.Fatal(err)
				}
			}
			a, err := app.New(cfg)
			if a != nil {
				a.Close()
				t.Fatal("returned usable app after database failure")
			}
			if err == nil || !strings.Contains(err.Error(), "configured observation database") {
				t.Fatalf("missing startup error: %v", err)
			}
		})
	}
}

func TestBaselineOpenFailureCleansUpObservationDatabase(t *testing.T) {
	cfg := testConfig()
	cfg.DatabasePath = filepath.Join(t.TempDir(), "partial.db")
	db, err := sql.Open("sqlite", cfg.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	// Observations can initialize, but this conflicting index prevents the
	// baseline table from being created, exercising the second-open failure.
	_, setupErr := db.Exec("CREATE TABLE blocker (id INTEGER); CREATE INDEX baseline_snapshots ON blocker(id)")
	closeErr := db.Close()
	if setupErr != nil {
		t.Fatal(setupErr)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	a, err := app.New(cfg)
	if a != nil {
		a.Close()
		t.Fatal("returned partial application")
	}
	if err == nil || !strings.Contains(err.Error(), "configured baseline database") {
		t.Fatalf("expected baseline initialization error: %v", err)
	}
	// Windows refuses deletion while SQLite still holds the database file open.
	if err := os.Remove(cfg.DatabasePath); err != nil {
		t.Fatalf("database handle leaked: %v", err)
	}
}

func TestCloseDoesNotCloseInjectedStore(t *testing.T) {
	s, err := store.OpenSQLiteObservationStore(context.Background(), filepath.Join(t.TempDir(), "external.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a := newTestApp(t, testConfig(), app.WithObservationStore(s))
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveObservations(context.Background(), collect.NormalEvaluationScenario().Observations); err != nil {
		t.Fatalf("closed caller-owned store: %v", err)
	}
}
