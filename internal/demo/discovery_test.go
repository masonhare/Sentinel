package demo_test

import (
	"context"
	"path/filepath"
	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
	"project-sentinel/internal/demo"
	"project-sentinel/internal/discovery"
	"sync/atomic"
	"testing"
	"time"
)

func TestSimulationRunsProductionDiscoveryEngine(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	path := filepath.Join(t.TempDir(), "discovery.db")
	a, err := app.New(demo.SafeConfig(config.Config{Port: 8080}, path))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	source := &demo.Source{Learning: a.Learning()}
	source.Now = func() time.Time { return time.Now().Add(time.Minute) }
	// Fix the population epoch before the worker starts.
	_, _ = source.Collect(ctx)
	source.Now = func() time.Time { return time.Now().Add(time.Minute + 8*time.Second) }
	done := make(chan struct{})
	go func() {
		defer close(done)
		discovery.RunWithInputs(ctx, a.ObservationStore(), a.Learning(), source.DiscoveryInputs())
	}()
	defer func() { cancel(); <-done }()
	sawProgress := false
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		s := a.Learning().DiscoveryReport()
		if s.SweepTotal == 254 && s.SweepCompleted > 0 && s.SweepCompleted < 254 {
			sawProgress = true
		}
		if !s.SweepFinishedAt.IsZero() && s.ProbesCompleted == 2 && s.ProbesPending == 0 {
			if !sawProgress || s.Engine != "native" || s.SweepCompleted != 254 || s.Hosts != 2 || s.ProbesPending != 0 {
				t.Fatalf("production discovery progress missing: %+v", s)
			}
			p := a.Learning().DeviceProfile("10.77.0.11")
			c := discovery.Classify(p.Name, p.Fingerprint, p.Ports, "")
			if c.Category != "Printer" || c.Confidence != "advertised" {
				t.Fatalf("classifier bypassed: %+v", c)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("discovery did not complete: %+v", a.Learning().DiscoveryReport())
}

func TestNewArrivalsAreIdentifiedWithoutRestartingCompletedSearch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, err := app.New(demo.SafeConfig(config.Config{Port: 8080}, filepath.Join(t.TempDir(), "fresh-discovery.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	var elapsed atomic.Int64
	start := time.Now().UTC()
	source := &demo.Source{Learning: a.Learning(), Now: func() time.Time { return start.Add(time.Duration(elapsed.Load()) * time.Second) }}
	_, _ = source.Collect(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		discovery.RunWithInputs(ctx, a.ObservationStore(), a.Learning(), source.DiscoveryInputs())
	}()
	defer func() { cancel(); <-done }()
	wait := func(check func() bool) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			if check() {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatalf("search did not advance: %+v", a.Learning().DiscoveryReport())
	}
	wait(func() bool {
		s := a.Learning().DiscoveryReport()
		return !s.SweepFinishedAt.IsZero() && s.ProbesCompleted == 0 && s.ProbesPending == 0
	})
	if a.Learning().DiscoveryReport().Hosts != 0 {
		t.Fatal("initial sweep did not discover the empty initial inventory")
	}
	initial := a.Learning().DiscoveryReport()
	if initial.SweepReason != "initial" || !initial.NextSweepAt.After(initial.SweepFinishedAt) {
		t.Fatalf("initial search must publish its reason and next schedule: %+v", initial)
	}
	elapsed.Store(45)
	_, _ = source.Collect(ctx)
	wait(func() bool {
		s := a.Learning().DiscoveryReport()
		return len(s.ActiveTargets) > 0 && s.ProbesPending == 5
	})
	// Pending addresses have no supplied name/model answers yet. Slow replies
	// must leave genuine queued and active work visible over a UI update cycle.
	state := a.Learning().DiscoveryReport()
	if len(state.ActiveTargets) > 4 || state.ProbesPending <= len(state.ActiveTargets) || state.BatchCompleted != 0 {
		t.Fatalf("missing real queued/active work: %+v", state)
	}
	if p := a.Learning().DeviceProfile("10.77.0.11"); !p.Checked.IsZero() || p.Fingerprint.Engine != "" {
		t.Fatalf("metadata supplied before identification completed: %+v", p)
	}
	wait(func() bool {
		s := a.Learning().DiscoveryReport()
		return s.BatchCompleted == 5 && s.ProbesPending == 0
	})
	if state := a.Learning().DiscoveryReport(); state.SweepPass != initial.SweepPass || state.SweepReason != "initial" || !state.SweepFinishedAt.Equal(initial.SweepFinishedAt) || state.Hosts != 0 {
		t.Fatalf("direct identification incorrectly restarted or rewrote the completed subnet search: %+v", state)
	}
	if p := a.Learning().DeviceProfile("10.77.0.11"); p.Checked.IsZero() || discovery.Classify(p.Name, p.Fingerprint, p.Ports, "").Category != "Printer" {
		t.Fatalf("new arrival was not identified directly: %+v", p)
	}
}

func TestDemoSearchHonorsSubnetScope(t *testing.T) {
	source := &demo.Source{}
	search := source.DiscoveryInputs().Search
	total := 0
	found := search(context.Background(), []string{"10.77.0.128/30"}, func(done, n int) { total = n })
	if total != 2 {
		t.Fatalf("expected only requested fixture addresses checked, got %d", total)
	}
	for _, e := range found {
		if e.IP != "10.77.0.129" && e.IP != "10.77.0.130" {
			t.Fatal("out-of-scope result", e.IP)
		}
	}
}
