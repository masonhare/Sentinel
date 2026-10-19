package learning

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
)

func TestLearningReviewApprovalHistoryAndRestart(t *testing.T) {
	for _, disk := range []bool{false, true} {
		t.Run(map[bool]string{false: "memory", true: "sqlite"}[disk], func(t *testing.T) {
			ctx := context.Background()
			var observations core.ObservationStore = store.NewObservationMemoryStore()
			var baselines core.BaselineStore = store.NewBaselineMemoryStore()
			path := ""
			if disk {
				path = filepath.Join(t.TempDir(), "live.db")
				o, err := store.OpenSQLiteObservationStore(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				defer o.Close()
				b, err := store.OpenSQLiteBaselineStore(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				defer b.Close()
				observations, baselines = o, b
			}
			s, err := New(ctx, path, observations, baselines)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { s.Close() }()
			start := time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)
			if err := s.Start(ctx, "demo", start); err == nil {
				t.Fatal("learning started without capture coverage")
			}
			if err := s.Heartbeat(ctx, "capture-a", start); err != nil {
				t.Fatal(err)
			}
			if err := s.Start(ctx, "demo", start); err != nil {
				t.Fatal(err)
			}
			if err := s.Review(ctx, start.Add(time.Second)); !errors.Is(err, ErrInsufficient) {
				t.Fatalf("early review: %v", err)
			}
			items := []core.Observation{}
			for i := 0; i < 40; i++ {
				bytes := int64(100 + i%5)
				if i == 39 {
					bytes = 100000
				}
				items = append(items, core.Observation{DeviceID: "192.168.1.10", Destination: "1.1.1.1", Protocol: "https", Bytes: bytes, Connections: 1, ObservedAt: start.Add(time.Duration(i*10+1) * time.Second)})
			}
			if err := observations.SaveObservations(ctx, items); err != nil {
				t.Fatal(err)
			}
			for i := 2; i <= 420; i += 2 {
				if err := s.Heartbeat(ctx, "capture-a", start.Add(time.Duration(i)*time.Second)); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := baselines.GetCurrent(ctx, items[0].DeviceID); !errors.Is(err, core.ErrBaselineNotFound) {
				t.Fatal("candidate became active before approval")
			}
			if err := s.Review(ctx, start.Add(420*time.Second)); err != nil {
				t.Fatal(err)
			}
			status, err := s.Status(ctx, start.Add(420*time.Second))
			if err != nil {
				t.Fatal(err)
			}
			if status.Phase != "review" || len(status.Profiles) != 1 || !status.Profiles[0].Eligible {
				t.Fatalf("review: %+v", status)
			}
			candidate := status.Profiles[0].Snapshot
			if candidate.P95Bytes > 104 || candidate.P95Bytes < 100 || candidate.NormalVolume.Max == 100000 || candidate.SampleWindows < 40 || candidate.TimingReady {
				t.Fatalf("incorrect robust profile: %+v", candidate)
			}
			if err := s.Approve(ctx, items[0].DeviceID, start.Add(421*time.Second)); err != nil {
				t.Fatal(err)
			}
			active, err := baselines.GetCurrent(ctx, items[0].DeviceID)
			if err != nil || active.Version != candidate.Version {
				t.Fatalf("approval: %+v %v", active, err)
			}
			if err := s.Approve(ctx, items[0].DeviceID, start.Add(422*time.Second)); err != nil {
				t.Fatal(err)
			}
			status, _ = s.Status(ctx, start.Add(422*time.Second))
			if len(status.Versions) != 1 {
				t.Fatal("repeat approval appended another version")
			}
			if disk {
				if err := s.Close(); err != nil {
					t.Fatal(err)
				}
				s, err = New(ctx, path, observations, baselines)
				if err != nil {
					t.Fatal(err)
				}
				status, err = s.Status(ctx, start.Add(430*time.Second))
				if err != nil || len(status.Versions) != 1 || status.CaptureHealthy {
					t.Fatalf("restart: %+v %v", status, err)
				}
			}
			if err := s.Heartbeat(ctx, "capture-b", start.Add(440*time.Second)); err != nil {
				t.Fatal(err)
			}
			if err := s.Start(ctx, "demo", start.Add(440*time.Second)); err != nil {
				t.Fatal(err)
			}
			old, err := baselines.GetCurrent(ctx, items[0].DeviceID)
			if err != nil || old.Version != candidate.Version {
				t.Fatal("relearning replaced active profile")
			}
			if err := s.Cancel(ctx); err != nil {
				t.Fatal(err)
			}
			status, _ = s.Status(ctx, start.Add(441*time.Second))
			if len(status.Versions) != 1 || status.Versions[0].Snapshot.Version != candidate.Version {
				t.Fatal("history changed during relearning")
			}
			secondStart := start.Add(450 * time.Second)
			if err := s.Heartbeat(ctx, "capture-c", secondStart); err != nil {
				t.Fatal(err)
			}
			if err := s.Start(ctx, "demo", secondStart); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 8; i++ {
				if err := observations.SaveObservations(ctx, []core.Observation{{DeviceID: items[0].DeviceID, Destination: "2.2.2.2", Protocol: "https", Bytes: 500, Connections: 1, ObservedAt: secondStart.Add(time.Duration(i*10+1) * time.Second)}}); err != nil {
					t.Fatal(err)
				}
			}
			for i := 2; i <= 100; i += 2 {
				if err := s.Heartbeat(ctx, "capture-c", secondStart.Add(time.Duration(i)*time.Second)); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.Review(ctx, secondStart.Add(100*time.Second)); err != nil {
				t.Fatal(err)
			}
			if err := s.Approve(ctx, items[0].DeviceID, secondStart.Add(101*time.Second)); err != nil {
				t.Fatal(err)
			}
			status, err = s.Status(ctx, secondStart.Add(102*time.Second))
			if err != nil || len(status.Versions) != 2 || status.Versions[0].Snapshot.Version != candidate.Version || status.Versions[1].Snapshot.Version == candidate.Version {
				t.Fatalf("retraining history: %+v %v", status.Versions, err)
			}
			active, err = baselines.GetCurrent(ctx, items[0].DeviceID)
			if err != nil || active.Version != status.Versions[1].Snapshot.Version || active.NormalVolume.Max != 500 {
				t.Fatalf("approved replacement: %+v %v", active, err)
			}
		})
	}
}

func TestCoverageGapsNeverBecomeIdleTrainingWindows(t *testing.T) {
	ctx := context.Background()
	o := store.NewObservationMemoryStore()
	b := store.NewBaselineMemoryStore()
	s, _ := New(ctx, "", o, b)
	defer s.Close()
	t0 := time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)
	s.Heartbeat(ctx, "a", t0)
	s.Start(ctx, "demo", t0)
	items := []core.Observation{{DeviceID: "a", Destination: "x", Protocol: "https", Bytes: 5, Connections: 1, ObservedAt: t0.Add(time.Second)}}
	if err := o.SaveObservations(ctx, items); err != nil {
		t.Fatal(err)
	}
	for i := 2; i <= 20; i += 2 {
		s.Heartbeat(ctx, "a", t0.Add(time.Duration(i)*time.Second))
	}
	for i := 80; i <= 100; i += 2 {
		s.Heartbeat(ctx, "b", t0.Add(time.Duration(i)*time.Second))
	}
	if s.Covered(t0.Add(20*time.Second), t0.Add(80*time.Second)) {
		t.Fatal("coverage gap counted as captured time")
	}
	status, err := s.Status(ctx, t0.Add(110*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Profiles) != 1 || status.Profiles[0].Snapshot.SampleWindows != 4 || status.Profiles[0].Eligible {
		t.Fatalf("gap became idle windows: %+v", status.Profiles)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Status(canceled, t0.Add(110*time.Second)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}

func TestIdentityLinksAndDNSNeedExplicitEvidence(t *testing.T) {
	ctx := context.Background()
	s, _ := New(ctx, "", store.NewObservationMemoryStore(), store.NewBaselineMemoryStore())
	defer s.Close()
	at := time.Now().UTC()
	s.Identity("192.168.1.10", "aa:bb:cc:dd:ee:00", at)
	s.Identity("192.168.1.11", "aa:bb:cc:dd:ee:00", at)
	if s.Canonical("192.168.1.11") != "192.168.1.11" {
		t.Fatal("identity merged without approval")
	}
	if err := s.Link(ctx, "192.168.1.11", "192.168.1.10"); err != nil {
		t.Fatal(err)
	}
	if s.Canonical("192.168.1.11") != "192.168.1.10" {
		t.Fatal("approved identity link missing")
	}
	if err := s.Link(ctx, "192.168.1.10", "192.168.1.11"); err == nil {
		t.Fatal("identity cycle allowed")
	}
	if err := s.Link(ctx, "unobserved", "192.168.1.10"); err == nil {
		t.Fatal("unsupported identity merge allowed")
	}
	s.DNS(DNSBinding{ClientIP: "192.168.1.11", Address: "1.1.1.1", Name: "updates.example", Seen: at, Expires: at.Add(time.Minute)})
	if s.Domain("192.168.1.10", "1.1.1.1", at.Add(time.Second)) != "updates.example" {
		t.Fatal("valid domain context missing")
	}
	if s.Domain("other-device", "1.1.1.1", at.Add(time.Second)) != "" || s.Domain("192.168.1.10", "1.1.1.1", at.Add(time.Hour)) != "" {
		t.Fatal("unrelated or expired DNS evidence trusted")
	}
}

func TestSparseIoTBurstsAndTimingRequireCoveredHistory(t *testing.T) {
	ctx := context.Background()
	o := store.NewObservationMemoryStore()
	s, err := New(ctx, "", o, store.NewBaselineMemoryStore())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	start := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(7*24*time.Hour + 10*time.Hour)
	state := State{Session: &Session{ID: "week", Start: start, Mode: "standard", Phase: "learning"}, Coverage: []Coverage{{Start: start, End: end, RunID: "continuous"}}}
	for day := 0; day < 7; day++ {
		if err := o.SaveObservations(ctx, []core.Observation{{DeviceID: "sensor", Destination: "updates.example", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: start.Add(time.Duration(day)*24*time.Hour + 9*time.Hour)}}); err != nil {
			t.Fatal(err)
		}
	}
	profiles, err := s.build(ctx, state, end.Add(10*time.Second))
	if err != nil || len(profiles) != 1 {
		t.Fatalf("profiles: %+v %v", profiles, err)
	}
	b := profiles[0].Snapshot
	if !profiles[0].Eligible || b.SampleWindows < 9000 || b.ActiveWindows != 7 || b.P95Bytes != 100 || !b.TimingReady || len(b.NormalActivity) != 1 || b.NormalActivity[0].Start != 9*time.Hour {
		t.Fatalf("sparse burst profile: %+v", profiles[0])
	}
	// Network age must not make a newly seen device's timing profile mature.
	if err := o.SaveObservations(ctx, []core.Observation{{DeviceID: "late-sensor", Destination: "updates.example", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: end.Add(-10 * time.Minute)}}); err != nil {
		t.Fatal(err)
	}
	lateProfiles, err := s.build(ctx, state, end.Add(10*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range lateProfiles {
		if profile.DeviceID == "late-sensor" && profile.Snapshot.TimingReady {
			t.Fatal("network age matured a newly observed device")
		}
	}
	state.Coverage = []Coverage{{Start: start, End: start.Add(40 * time.Minute), RunID: "short"}}
	profiles, err = s.build(ctx, state, end.Add(10*time.Second))
	if err != nil || profiles[0].Snapshot.TimingReady {
		t.Fatalf("downtime enabled timing rule: %+v %v", profiles, err)
	}
}
