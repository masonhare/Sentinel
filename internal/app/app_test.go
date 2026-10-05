package app_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"project-sentinel/internal/app"
	"project-sentinel/internal/collect"
	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
	"project-sentinel/internal/health"
	"project-sentinel/internal/store"
)

func testConfig() config.Config {
	return config.Config{
		ServiceName: "sentinel-test",
		Environment: "test",
		Port:        8080,
		Timeout:     time.Second,
	}
}

func newTestApp(t *testing.T, cfg config.Config, opts ...app.Option) *app.App {
	t.Helper()
	a, err := app.New(cfg, opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	return a
}

type countingObservationStore struct {
	core.ObservationStore
	mu         sync.Mutex
	saves      int
	savedTwice chan struct{}
	once       sync.Once
}

func (s *countingObservationStore) SaveObservations(ctx context.Context, observations []core.Observation) error {
	if err := s.ObservationStore.SaveObservations(ctx, observations); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saves++
	if s.saves >= 2 {
		s.once.Do(func() { close(s.savedTwice) })
	}
	return nil
}

func TestApp_ReadyOutputWithoutCollector(t *testing.T) {
	cfg := testConfig()
	application := newTestApp(t, cfg)

	var buf bytes.Buffer
	if err := application.Run(context.Background(), &buf); err != nil {
		t.Fatalf("unexpected Run error: %v", err)
	}

	expected := "sentinel-test core ready in test mode\n"
	if buf.String() != expected {
		t.Errorf("got %q, want %q", buf.String(), expected)
	}
}

func TestApp_HealthCheckFailure(t *testing.T) {
	cfg := testConfig()
	unhealthyChecker := health.NewChecker(config.Config{
		ServiceName: "", // blank service name triggers health failure
		Environment: "test",
	})
	application := newTestApp(t, cfg, app.WithHealthChecker(unhealthyChecker))

	var buf bytes.Buffer
	err := application.Run(context.Background(), &buf)
	if err == nil {
		t.Fatal("expected health check error, got nil")
	}
	if !strings.Contains(err.Error(), "health check failed") {
		t.Errorf("expected health check failure message, got: %v", err)
	}
}

func TestApp_IngestionUpdatesStorage_InMemory(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()

	normal := collect.NormalEvaluationScenario()
	collector := collect.NewFixtureCollector(normal.Observations)
	obsStore := store.NewObservationMemoryStore()

	application := newTestApp(t, cfg,
		app.WithCollector(collector),
		app.WithObservationStore(obsStore),
	)

	stored, err := application.Ingest(ctx)
	if err != nil {
		t.Fatalf("unexpected Ingest error: %v", err)
	}
	if len(stored) != len(normal.Observations) {
		t.Fatalf("ingested %d observations, want %d", len(stored), len(normal.Observations))
	}

	// Verify storage was updated
	start := normal.Observations[0].ObservedAt.Truncate(time.Hour)
	end := start.Add(time.Hour)
	queried, err := obsStore.ListObservations(ctx, "laptop-a", start, end)
	if err != nil {
		t.Fatalf("unexpected query error: %v", err)
	}
	if len(queried) != 2 {
		t.Errorf("expected 2 stored observations for laptop-a, got %d", len(queried))
	}
}

func TestApp_IngestionUpdatesStorage_SQLite(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()
	dbDir := t.TempDir()
	dbPath := filepath.Join(dbDir, "test-sentinel.db")

	sObs, err := store.OpenSQLiteObservationStore(ctx, dbPath)
	if err != nil {
		t.Fatalf("failed to open sqlite observation store: %v", err)
	}
	defer sObs.Close()

	sBase, err := store.OpenSQLiteBaselineStore(ctx, dbPath)
	if err != nil {
		t.Fatalf("failed to open sqlite baseline store: %v", err)
	}
	defer sBase.Close()

	normal := collect.NormalEvaluationScenario()
	collector := collect.NewFixtureCollector(normal.Observations)

	application := newTestApp(t, cfg,
		app.WithCollector(collector),
		app.WithObservationStore(sObs),
		app.WithBaselineStore(sBase),
	)

	stored, err := application.Ingest(ctx)
	if err != nil {
		t.Fatalf("unexpected Ingest error: %v", err)
	}
	if len(stored) != len(normal.Observations) {
		t.Fatalf("ingested %d observations, want %d", len(stored), len(normal.Observations))
	}

	// Verify SQLite store was updated
	start := normal.Observations[0].ObservedAt.Truncate(time.Hour)
	end := start.Add(time.Hour)
	queried, err := sObs.ListObservations(ctx, "laptop-a", start, end)
	if err != nil {
		t.Fatalf("unexpected query error: %v", err)
	}
	if len(queried) != 2 {
		t.Errorf("expected 2 stored observations in SQLite for laptop-a, got %d", len(queried))
	}
}

func TestApp_RunCycle_NormalFixtureProducesNoChanges(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()

	normal := collect.NormalEvaluationScenario()
	collector := collect.NewFixtureCollector(normal.Observations)

	application := newTestApp(t, cfg, app.WithCollector(collector))

	// Seed normal baseline
	if _, err := application.SeedNormalBaselines(ctx); err != nil {
		t.Fatalf("failed to seed normal baselines: %v", err)
	}

	changes, err := application.RunCycle(ctx, time.Time{}, time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("unexpected RunCycle error: %v", err)
	}
	if len(changes) != 0 {
		t.Fatalf("expected 0 changes for normal scenario, got %d: %+v", len(changes), changes)
	}

	if len(application.Changes()) != 0 {
		t.Fatalf("expected 0 stored changes, got %d", len(application.Changes()))
	}
}

func TestApp_RunCycle_ChangedScenarios(t *testing.T) {
	ctx := context.Background()
	expectedDeviations := map[string]string{
		"new-device":      "unknown-phone",
		"volume-spike":    "laptop-a",
		"new-destination": "camera-front",
		"unusual-timing":  "printer-office",
	}

	for _, scenario := range collect.ChangedEvaluationScenarios() {
		t.Run(scenario.Name, func(t *testing.T) {
			cfg := testConfig()

			// Timestamp shift +24h to simulate next-day detection
			shiftedObs := append([]core.Observation(nil), scenario.Observations...)
			for i := range shiftedObs {
				shiftedObs[i].ObservedAt = shiftedObs[i].ObservedAt.Add(24 * time.Hour)
			}
			collector := collect.NewFixtureCollector(shiftedObs)

			application := newTestApp(t, cfg, app.WithCollector(collector))

			// Seed normal baselines
			if _, err := application.SeedNormalBaselines(ctx); err != nil {
				t.Fatalf("failed to seed normal baselines: %v", err)
			}

			start := shiftedObs[0].ObservedAt.Truncate(time.Hour)
			end := start.Add(time.Hour)
			changes, err := application.RunCycle(ctx, start, end, end)
			if err != nil {
				t.Fatalf("unexpected RunCycle error: %v", err)
			}

			if len(changes) != 1 {
				t.Fatalf("expected 1 change for %s, got %d", scenario.Name, len(changes))
			}

			change := changes[0]
			expectedDevice := expectedDeviations[scenario.Name]
			if change.DeviceID != expectedDevice {
				t.Errorf("got device %q, want %q", change.DeviceID, expectedDevice)
			}
			if !strings.HasPrefix(change.ID, scenario.Name+"-") {
				t.Errorf("expected ID prefix %q, got %q", scenario.Name, change.ID)
			}
			if change.Risk != core.RiskMedium {
				t.Errorf("got risk %q, want medium", change.Risk)
			}
			if change.Status != core.StatusDetected {
				t.Errorf("got status %q, want detected", change.Status)
			}

			// Verify change was persisted in changeStore
			storedChanges := application.Changes()
			if len(storedChanges) != 1 {
				t.Fatalf("expected 1 stored change, got %d", len(storedChanges))
			}
			if storedChanges[0].ID != change.ID {
				t.Errorf("stored change ID %q does not match %q", storedChanges[0].ID, change.ID)
			}
		})
	}
}

func TestApp_ScheduledAnalysisRunsRepeatedCycles(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg := testConfig()
	normal := collect.NormalEvaluationScenario()
	obsStore := &countingObservationStore{
		ObservationStore: store.NewObservationMemoryStore(),
		savedTwice:       make(chan struct{}),
	}
	application := newTestApp(t, cfg,
		app.WithCollector(collect.NewFixtureCollector(normal.Observations)),
		app.WithObservationStore(obsStore),
	)
	if _, err := application.SeedNormalBaselines(ctx); err != nil {
		t.Fatalf("failed to seed normal baselines: %v", err)
	}

	var buf bytes.Buffer
	done, err := application.StartScheduledAnalysis(ctx, 5*time.Millisecond, &buf)
	if err != nil {
		t.Fatalf("StartScheduledAnalysis returned error: %v", err)
	}
	select {
	case <-obsStore.savedTwice:
	case <-time.After(time.Second):
		t.Fatal("scheduler did not run two analysis cycles")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("scheduled analysis returned error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("scheduler did not stop after cancellation")
	}

	start := normal.Observations[0].ObservedAt.Truncate(time.Hour)
	stored, err := obsStore.ListObservations(context.Background(), "laptop-a", start, start.Add(time.Hour))
	if err != nil {
		t.Fatalf("unexpected observation query error: %v", err)
	}
	if len(stored) < 4 {
		t.Fatalf("expected at least two saved cycles for laptop-a, got %d observations", len(stored))
	}
	output := buf.String()
	if !strings.Contains(output, "scheduled analysis enabled every 5ms") {
		t.Fatalf("missing scheduler start output: %s", output)
	}
	if !strings.Contains(output, "scheduled analysis detected 0 behavioral change(s)") {
		t.Fatalf("missing scheduler cycle output: %s", output)
	}
}

func TestApp_ScheduledAnalysisValidation(t *testing.T) {
	cfg := testConfig()
	application := newTestApp(t, cfg, app.WithCollector(collect.NewFixtureCollector(collect.NormalEvaluationScenario().Observations)))
	if _, err := application.StartScheduledAnalysis(context.Background(), 0, io.Discard); err == nil {
		t.Fatal("accepted non-positive analysis interval")
	}

	withoutCollector := newTestApp(t, cfg)
	if _, err := withoutCollector.StartScheduledAnalysis(context.Background(), time.Second, io.Discard); !errors.Is(err, app.ErrNoCollector) {
		t.Fatalf("got %v, want ErrNoCollector", err)
	}
}

func TestApp_Run_ReportsDetectedChanges(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()

	// Use changed scenario: new-device
	scenario := collect.ChangedEvaluationScenarios()[0] // new-device
	shiftedObs := append([]core.Observation(nil), scenario.Observations...)
	for i := range shiftedObs {
		shiftedObs[i].ObservedAt = shiftedObs[i].ObservedAt.Add(24 * time.Hour)
	}

	collector := collect.NewFixtureCollector(shiftedObs)
	application := newTestApp(t, cfg, app.WithCollector(collector))

	// Seed normal baselines
	if _, err := application.SeedNormalBaselines(ctx); err != nil {
		t.Fatalf("failed to seed normal baselines: %v", err)
	}

	var buf bytes.Buffer
	if err := application.Run(ctx, &buf); err != nil {
		t.Fatalf("unexpected Run error: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "sentinel-test core ready in test mode") {
		t.Errorf("missing ready line in output: %s", output)
	}
	if !strings.Contains(output, "ingested 1 observation(s)") {
		t.Errorf("missing ingestion count in output: %s", output)
	}
	if !strings.Contains(output, "detected 1 behavioral change(s):") {
		t.Errorf("missing detection header in output: %s", output)
	}
	if !strings.Contains(output, "unknown-phone") {
		t.Errorf("missing device ID in output: %s", output)
	}
}

func TestApp_ConfigurationFixtureScenario(t *testing.T) {
	cfg := config.Config{
		ServiceName:     "sentinel-auto",
		Environment:     "test",
		FixtureScenario: "volume-spike",
	}

	application := newTestApp(t, cfg)

	var buf bytes.Buffer
	if err := application.Run(context.Background(), &buf); err != nil {
		t.Fatalf("unexpected Run error: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "detected 1 behavioral change(s):") {
		t.Errorf("expected detection in output: %s", output)
	}
	if !strings.Contains(output, "laptop-a") {
		t.Errorf("expected laptop-a in output: %s", output)
	}
}

func TestApp_Cancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	cfg := testConfig()
	normal := collect.NormalEvaluationScenario()
	collector := collect.NewFixtureCollector(normal.Observations)
	application := newTestApp(t, cfg, app.WithCollector(collector))

	if _, err := application.Ingest(ctx); err == nil {
		t.Error("expected context canceled error from Ingest")
	}

	if _, err := application.DetectChanges(ctx, normal.Observations, time.Now(), time.Now().Add(time.Hour), time.Now()); err == nil {
		t.Error("expected context canceled error from DetectChanges")
	}

	if _, err := application.RunCycle(ctx, time.Time{}, time.Time{}, time.Time{}); err == nil {
		t.Error("expected context canceled error from RunCycle")
	}
}
