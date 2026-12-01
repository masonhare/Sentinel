package demo_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
	"project-sentinel/internal/demo"
	"project-sentinel/internal/detect"
	"project-sentinel/internal/httpapi"
	"project-sentinel/internal/learning"
	"strings"
	"testing"
	"time"
)

func TestClockCorrectionDoesNotStopDemoOrInventTrainingCoverage(t *testing.T) {
	ctx := context.Background()
	start := time.Now().UTC()
	now := start
	source := &demo.Source{Now: func() time.Time { return now }}
	a, err := app.New(demo.SafeConfig(config.Config{Port: 8080}, filepath.Join(t.TempDir(), "clock.db")), app.WithCollector(source))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	source.Learning = a.Learning()
	cycle := func() {
		t.Helper()
		if _, err := a.RunCycle(ctx, time.Time{}, time.Time{}, now); err != nil {
			t.Fatal("clock adjustment killed analysis", err)
		}
	}
	cycle()
	now = start.Add(time.Second)
	cycle()
	before, err := a.Learning().Status(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	cycle() // A repeated timestamp must not terminate the source.
	now = start.Add(-time.Minute)
	cycle()
	backward, err := a.Learning().Status(ctx, now)
	if err != nil || backward.CaptureHealthy {
		t.Fatal("future heartbeat counted as current capture", err)
	}
	if err = a.Learning().Start(ctx, "demo", now); !errors.Is(err, learning.ErrConflict) {
		t.Fatal("learning accepted a future heartbeat", err)
	}
	now = start.Add(2 * time.Second)
	cycle()
	after, err := a.Learning().Status(ctx, now)
	if err != nil || !after.CaptureHealthy {
		t.Fatal("demo did not recover when time advanced", err)
	}
	if after.CoveredSeconds > before.CoveredSeconds+1.01 {
		t.Fatal("clock rollback created coverage", before.CoveredSeconds, after.CoveredSeconds)
	}
	if err = a.Learning().Start(ctx, "demo", now); err != nil {
		t.Fatal("recovered capture cannot start learning", err)
	}
	now = start.Add(time.Second)
	cycle() // A correction during an active learning session must also survive.
	now = start.Add(3 * time.Second)
	cycle()
	active, err := a.Learning().Status(ctx, now)
	if err != nil || !active.CaptureHealthy || active.Phase != "learning" {
		t.Fatal("active learning failed to recover", active.Phase, err)
	}
}

func TestDiscoveryOnlyAddressesGainCaptureHistoryThroughSharedAPI(t *testing.T) {
	ctx := context.Background()
	start := time.Now().UTC()
	now := start
	source := &demo.Source{Now: func() time.Time { return now }}
	a, err := app.New(demo.SafeConfig(config.Config{Port: 8080}, filepath.Join(t.TempDir(), "coverage.db")), app.WithCollector(source))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	source.Learning = a.Learning()
	if _, err = a.Ingest(ctx); err != nil {
		t.Fatal(err)
	}
	now = start.Add(130 * time.Second)
	inputs := source.DiscoveryInputs()
	found := inputs.Search(ctx, []string{"10.77.0.0/24"}, func(int, int) {})
	if len(found) != 9 {
		t.Fatalf("expected discovery-only responses: %+v", found)
	}
	for _, e := range found {
		if err = a.Learning().Enrich(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	server, err := httpapi.New(8080, time.Second, nil)
	if err != nil {
		t.Fatal(err)
	}
	server.RegisterDevices(a.ObservationStore(), a.ChangeStore(), a.Learning())
	for _, sample := range []struct{ seconds, missing int }{{130, 1}, {159, 1}, {165, 0}} {
		now = start.Add(time.Duration(sample.seconds) * time.Second)
		if _, err = a.Ingest(ctx); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		server.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/devices", nil))
		var rows []httpapi.DeviceResponse
		if err = json.Unmarshal(w.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		missing := 0
		seen := map[string]bool{}
		for _, d := range rows {
			if d.TotalBytes == 0 && d.TotalConnections == 0 {
				missing++
			}
			seen[d.DeviceID] = true
		}
		if missing != sample.missing || !seen["10.77.0.18"] {
			t.Fatalf("at %ds: missing=%d rows=%+v", sample.seconds, missing, rows)
		}
	}
}

func TestSyntheticSourceUsesRealLearningApprovalAndDetection(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "dynamic.db")
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	source := &demo.Source{Now: func() time.Time { return now }}
	a, err := app.New(demo.SafeConfig(config.Config{Port: 8080}, path), app.WithCollector(source))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	source.Learning = a.Learning()
	source.Baselines = a.BaselineStore()
	if _, err = a.RunCycle(ctx, time.Time{}, time.Time{}, now); err != nil {
		t.Fatal(err)
	}
	if err = a.Learning().Start(ctx, "demo", now); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		now = now.Add(time.Second)
		if _, err = a.RunCycle(ctx, time.Time{}, time.Time{}, now); err != nil {
			t.Fatal(err)
		}
	}
	if err = a.Learning().Review(ctx, now); err != nil {
		t.Fatal(err)
	}
	status, err := a.Learning().Status(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	ready := false
	for _, p := range status.Profiles {
		if p.DeviceID == "10.77.0.13" && p.Eligible {
			ready = true
		}
	}
	if !ready {
		t.Fatalf("same learning service did not produce ready laptop: %+v", status.Profiles)
	}
	for _, p := range status.Profiles {
		if p.Eligible {
			if err = a.Learning().Approve(ctx, p.DeviceID, now); err != nil {
				t.Fatal(err)
			}
		}
	}
	b, err := a.BaselineStore().GetCurrent(ctx, "10.77.0.10")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 240; i++ {
		now = now.Add(time.Second)
		if _, err = a.RunCycle(ctx, time.Time{}, time.Time{}, now); err != nil {
			t.Fatal(err)
		}
	}
	found := false
	for _, c := range a.Changes() {
		if c.DeviceID == "10.77.0.10" && strings.HasPrefix(c.ID, "volume-spike") && c.CreatedAt.After(b.BuiltAt) {
			found = true
		}
	}
	mainStory := false
	counts := map[core.RiskLevel]int{}
	for _, c := range a.Changes() {
		counts[c.Risk]++
		if c.DeviceID == "10.77.0.13" && c.Risk == core.RiskHigh && strings.Contains(c.Summary, "backup-vault.healthbackup.test") {
			mainStory = true
		}
	}
	if !(counts[core.RiskLow] > 0 && counts[core.RiskMedium] > 0 && counts[core.RiskHigh] > 0 && counts[core.RiskCritical] == 0) {
		t.Fatalf("unexpected generated risk distribution: %+v", counts)
	}
	if !mainStory {
		t.Fatal("approved clinic laptop never generated the high-risk backup finding through the real detector")
	}
	if !found {
		t.Fatal("dynamic observations did not produce a new real-detector finding")
	}
	if _, err = a.ResetNetwork(ctx, now); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Second)
	if _, err = a.RunCycle(ctx, time.Time{}, time.Time{}, now); err != nil {
		t.Fatal(err)
	}
	devices, err := a.ObservationStore().ListDevices(ctx)
	if err != nil || len(devices) != 0 {
		t.Fatalf("reset did not restart with empty arrivals: %d %v", len(devices), err)
	}
	now = now.Add(8 * time.Second)
	if _, err = a.RunCycle(ctx, time.Time{}, time.Time{}, now); err != nil {
		t.Fatal(err)
	}
	devices, err = a.ObservationStore().ListDevices(ctx)
	if err != nil || len(devices) != 2 {
		t.Fatalf("fresh arrival wave failed: %d %v", len(devices), err)
	}
}

func TestFreshSimulationStartsEmptyAndNeverApprovesAutomatically(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	start := now
	source := &demo.Source{Now: func() time.Time { return now }}
	a, err := app.New(demo.SafeConfig(config.Config{Port: 8080}, filepath.Join(t.TempDir(), "fresh.db")), app.WithCollector(source))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	source.Learning = a.Learning()
	source.Baselines = a.BaselineStore()
	for _, sample := range []struct{ seconds, count int }{{0, 0}, {1, 0}, {3, 0}, {6, 2}, {20, 4}, {60, 6}, {150, 8}, {179, 9}, {300, 9}, {86400, 9}} {
		now = start.Add(time.Duration(sample.seconds) * time.Second)
		if _, err = a.RunCycle(ctx, time.Time{}, time.Time{}, now); err != nil {
			t.Fatal(err)
		}
		devices, err := a.ObservationStore().ListDevices(ctx)
		if err != nil || len(devices) != sample.count {
			t.Fatalf("at %ds: got %d addresses, want %d: %v", sample.seconds, len(devices), sample.count, err)
		}
		status, err := a.Learning().Status(ctx, now)
		if err != nil || len(status.Versions) != 0 || status.Session != nil || status.Phase != "untrained" {
			t.Fatalf("automatic learning or approval: %+v %v", status, err)
		}
	}
	if len(a.Changes()) != 0 {
		t.Fatal("untrained simulation manufactured findings")
	}
}

func TestRareSyntheticTransferRequiresRealCriticalEvidence(t *testing.T) {
	for _, mature := range []bool{false, true} {
		t.Run(fmt.Sprintf("mature-%t", mature), func(t *testing.T) {
			ctx := context.Background()
			start := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
			now := start
			source := &demo.Source{Now: func() time.Time { return now }}
			a, err := app.New(demo.SafeConfig(config.Config{Port: 8080}, filepath.Join(t.TempDir(), "risk.db")), app.WithCollector(source))
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			source.Learning = a.Learning()
			source.Baselines = a.BaselineStore()
			// A test fixture for an operator-approved historical schedule, never added
			// to a user's fresh simulation or produced by a short learning session.
			b := core.BaselineSnapshot{DeviceID: "10.77.0.10", Version: "historical-test", TimingReady: mature, LearnedFrom: start.Add(-8 * 24 * time.Hour), LearnedUntil: start, BuiltAt: start, MeasurementWindow: 10 * time.Second, NormalVolume: core.ByteRange{Max: 1000}, NormalDestinations: []string{"updates.clinic.test"}, NormalActivity: []core.DailyActivityWindow{{Start: 0, End: time.Hour}}}
			if err = a.BaselineStore().Save(ctx, b); err != nil {
				t.Fatal(err)
			}
			if _, err = source.Collect(ctx); err != nil {
				t.Fatal(err)
			}
			var evidence []core.Observation
			for i := 0; i < 10; i++ {
				now = start.Add(time.Duration(900+i) * time.Second)
				items, err := source.Collect(ctx)
				if err != nil {
					t.Fatal(err)
				}
				for _, o := range items {
					if o.DeviceID == b.DeviceID {
						evidence = append(evidence, o)
					}
				}
			}
			detector, err := detect.New(a.BaselineStore(), detect.DefaultConfig())
			if err != nil {
				t.Fatal(err)
			}
			findings, err := detector.Detect(ctx, evidence, start.Add(900*time.Second), start.Add(910*time.Second), now)
			if err != nil {
				t.Fatal(err)
			}
			critical := false
			for _, f := range findings {
				critical = critical || f.Risk == core.RiskCritical
			}
			if critical != mature {
				t.Fatalf("critical=%t with mature schedule=%t: %+v", critical, mature, findings)
			}
		})
	}
}

func TestSimulationBufferMeasuresPendingEntriesAndRealFlushes(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	start := now
	source := &demo.Source{Now: func() time.Time { return now }}
	a, err := app.New(demo.SafeConfig(config.Config{Port: 8080}, filepath.Join(t.TempDir(), "buffer.db")), app.WithCollector(source))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	source.Learning = a.Learning()
	for i := 0; i <= 4; i++ {
		now = start.Add(time.Duration(i) * time.Second)
		items, err := source.Collect(ctx)
		if err != nil || len(items) != 0 {
			t.Fatalf("early flush: %d %v", len(items), err)
		}
	}
	pending := source.CollectionDiagnostics()
	if pending.BufferCapacity != 10000 || pending.BufferEntries == 0 || pending.Ingested == 0 || pending.DroppedRecords != 0 {
		t.Fatalf("unmeasured or fake telemetry: %+v", pending)
	}
	now = start.Add(5 * time.Second)
	flushed, err := source.Collect(ctx)
	if err != nil || len(flushed) == 0 {
		t.Fatalf("no real flush: %v", err)
	}
	empty := source.CollectionDiagnostics()
	if empty.BufferEntries != 0 || empty.BufferCapacity != 10000 || empty.Ingested <= pending.Ingested {
		t.Fatalf("flush metrics wrong: %+v", empty)
	}
	now = start.Add(6 * time.Second)
	_, _ = source.Collect(ctx)
	if source.CollectionDiagnostics().BufferEntries == 0 {
		t.Fatal("buffer did not refill")
	}
}
