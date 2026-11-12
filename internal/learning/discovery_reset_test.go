package learning

import (
	"context"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/store"
	"testing"
	"time"
)

func TestResetRejectsLateDiscoveryStatusAndClearsAllProgress(t *testing.T) {
	s, err := New(context.Background(), "", store.NewObservationMemoryStore(), store.NewBaselineMemoryStore())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	old := discovery.EngineStatus{Available: true, Engine: "native", Stage: "fingerprinting", BatchTotal: 16, BatchCompleted: 16, ProbesCompleted: 20, ProbesPending: 18, SweepRunning: true, SweepTotal: 1022, SweepCompleted: 170, ActiveTargets: []string{"10.7.0.8"}, Hosts: 24, Error: "old error"}
	s.DiscoveryState(old)
	cutoff := time.Now().UTC().Add(time.Second)
	if err = s.ResetNetwork(context.Background(), store.NewChangeMemoryStore(), cutoff); err != nil {
		t.Fatal(err)
	}
	s.DiscoveryState(old)
	fresh := s.DiscoveryReport()
	if fresh.Stage != "resetting" || !fresh.ResetAt.Equal(cutoff) || fresh.BatchTotal != 0 || fresh.BatchCompleted != 0 || fresh.ProbesCompleted != 0 || fresh.ProbesPending != 0 || fresh.SweepCompleted != 0 || fresh.SweepTotal != 0 || fresh.Hosts != 0 || len(fresh.ActiveTargets) != 0 || fresh.Error != "" || !fresh.SweepFinishedAt.IsZero() {
		t.Fatalf("old scan restored progress: %+v", fresh)
	}
	s.DiscoveryState(discovery.EngineStatus{Available: true, Engine: "native", ResetAt: cutoff, Stage: "identifying", SweepRunning: true, SweepTotal: 254})
	if fresh = s.DiscoveryReport(); fresh.SweepTotal != 254 || fresh.Stage != "identifying" {
		t.Fatalf("new generation not accepted: %+v", fresh)
	}
}
