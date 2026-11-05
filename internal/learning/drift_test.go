package learning

import (
	"context"
	"errors"
	"path/filepath"
	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
	"testing"
	"time"
)

func TestDriftProposalsRequireCoveredPersistenceAndExplicitApproval(t *testing.T) {
	for _, disk := range []bool{false, true} {
		t.Run(map[bool]string{false: "memory", true: "sqlite"}[disk], func(t *testing.T) {
			ctx := context.Background()
			path := ""
			var obs core.ObservationStore = store.NewObservationMemoryStore()
			var bs core.BaselineStore = store.NewBaselineMemoryStore()
			if disk {
				path = filepath.Join(t.TempDir(), "drift.db")
				o, err := store.OpenSQLiteObservationStore(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				defer o.Close()
				obs = o
				b, err := store.OpenSQLiteBaselineStore(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				defer b.Close()
				bs = b
			}
			end := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
			start := end.Add(-3 * time.Hour)
			now := end.Add(20 * time.Second)
			old := core.BaselineSnapshot{DeviceID: "192.168.8.25", Version: "old", LearnedFrom: start.Add(-2 * time.Hour), LearnedUntil: start.Add(-time.Hour), BuiltAt: start.Add(-time.Hour), MeasurementWindow: time.Minute, NormalVolume: core.ByteRange{Max: 100}, NormalDestinations: []string{"old-peer"}, NormalProtocols: []string{"https"}, NormalActivity: []core.DailyActivityWindow{{Start: 0, End: 24 * time.Hour}}}
			if err := bs.Save(ctx, old); err != nil {
				t.Fatal(err)
			}
			s, err := New(ctx, path, obs, bs)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { s.Close() }()
			s.state.Versions = []Version{{Snapshot: old, ApprovedAt: old.BuiltAt, SessionID: "original"}}
			items := []core.Observation{}
			for i := 0; i < 180; i++ {
				items = append(items, core.Observation{DeviceID: old.DeviceID, Destination: "new-peer", Protocol: "https", Bytes: 300, Connections: 1, ObservedAt: start.Add(time.Duration(i)*time.Minute + time.Second)})
			}
			if err := obs.SaveObservations(ctx, items); err != nil {
				t.Fatal(err)
			}
			// Missing capture coverage cannot generate drift, despite substantial traffic.
			if err := s.AnalyzeDrift(ctx, now); err != nil {
				t.Fatal(err)
			}
			if len(s.state.Drift) != 0 {
				t.Fatal("uncovered data created proposal")
			}
			s.state.Coverage = []Coverage{{Start: start, End: end, RunID: "capture"}}
			if err := s.AnalyzeDrift(ctx, now); err != nil {
				t.Fatal(err)
			}
			if len(s.state.Drift) != 1 || len(s.state.Drift[0].Reasons) != 2 {
				t.Fatalf("proposals: %+v", s.state.Drift)
			}
			id := s.state.Drift[0].ID
			current, _ := bs.GetCurrent(ctx, old.DeviceID)
			if current.Version != "old" {
				t.Fatal("proposal silently changed baseline")
			}
			if err := s.AnalyzeDrift(ctx, now); err != nil {
				t.Fatal(err)
			}
			if len(s.state.Drift) != 1 {
				t.Fatal("duplicate proposal")
			}
			if disk {
				s.Close()
				s, err = New(ctx, path, obs, bs)
				if err != nil {
					t.Fatal(err)
				}
				if len(s.state.Drift) != 1 {
					t.Fatal("proposal lost after restart")
				}
			}
			if err := s.ResolveDrift(ctx, id, true, now); err != nil {
				t.Fatal(err)
			}
			current, _ = bs.GetCurrent(ctx, old.DeviceID)
			if current.Version != id || current.NormalVolume.Max != 300 || len(s.state.Versions) != 2 || s.state.Versions[0].Snapshot.Version != "old" {
				t.Fatalf("approval: %+v", current)
			}
			if err := s.ResolveDrift(ctx, id, true, now); !errors.Is(err, ErrConflict) {
				t.Fatal("duplicate approval accepted", err)
			}
			if disk {
				s.Close()
				s, err = New(ctx, path, obs, bs)
				if err != nil {
					t.Fatal(err)
				}
				if s.state.Drift[0].Status != "approved" || len(s.state.Versions) != 2 {
					t.Fatal("decision/history lost")
				}
			}
		})
	}
}

func TestDriftDecisionRejectsStaleExpiredOrOutOfScopeAndAllowsDismissal(t *testing.T) {
	ctx := context.Background()
	bs := store.NewBaselineMemoryStore()
	s, _ := New(ctx, "", store.NewObservationMemoryStore(), bs)
	defer s.Close()
	now := time.Now().UTC()
	base := core.BaselineSnapshot{DeviceID: "host", Version: "base", LearnedFrom: now.Add(-2 * time.Hour), LearnedUntil: now.Add(-time.Hour), BuiltAt: now.Add(-time.Hour), MeasurementWindow: time.Minute, NormalVolume: core.ByteRange{Max: 10}}
	bs.Save(ctx, base)
	s.state.Drift = []DriftProposal{{ID: "test", DeviceID: "host", Base: base, Candidate: base, Status: "pending", CreatedAt: now}}
	changed := base
	changed.Version = "replacement"
	bs.Save(ctx, changed)
	if err := s.ResolveDrift(ctx, "test", true, now); !errors.Is(err, ErrConflict) {
		t.Fatal("stale proposal accepted", err)
	}
	if err := s.ResolveDrift(ctx, "test", false, now); err != nil {
		t.Fatal(err)
	}
	current, _ := bs.GetCurrent(ctx, "host")
	if current.Version != "replacement" || len(s.state.Versions) != 0 || s.state.Drift[0].Status != "dismissed" {
		t.Fatal("dismissal changed baseline")
	}
	s.state.Drift[0].Status = "pending"
	s.state.Drift[0].Base = changed
	s.state.Drift[0].CreatedAt = now.Add(-25 * time.Hour)
	if err := s.ResolveDrift(ctx, "test", true, now); !errors.Is(err, ErrConflict) {
		t.Fatal("expired proposal accepted", err)
	}
	s.localAddress = func(string) bool { return false }
	if err := s.ResolveDrift(ctx, "test", true, now); !errors.Is(err, ErrConflict) {
		t.Fatal("foreign identity approved", err)
	}
}

func TestDriftIgnoresBriefSpikesAndSparseCoverage(t *testing.T) {
	b := core.BaselineSnapshot{MeasurementWindow: time.Minute, NormalVolume: core.ByteRange{Max: 100}, NormalDestinations: []string{"known"}, NormalProtocols: []string{"https"}}
	h := core.BaselineSnapshot{MeasurementWindow: time.Minute, NormalVolume: core.ByteRange{Max: 100}, SampleWindows: 60, ActiveWindows: 20, NormalDestinations: []string{"known"}, NormalProtocols: []string{"https"}}
	hours := []core.BaselineSnapshot{h, h, h}
	hours[2].NormalVolume.Max = 10000
	hours[2].NormalDestinations = []string{"brief-new"}
	if len(driftChanges(b, hours)) != 0 {
		t.Fatal("isolated change proposed")
	}
	for i := range hours {
		hours[i].NormalVolume.Max = 200
		hours[i].SampleWindows = 53
	}
	if len(driftChanges(b, hours)) != 0 {
		t.Fatal("sparse coverage proposed")
	}
}
