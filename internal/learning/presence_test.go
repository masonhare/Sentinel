package learning

import (
	"context"
	"path/filepath"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/store"
	"testing"
	"time"
)

func TestPresenceSurvivesRestartAndRejectsOldEvidence(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "presence.db")
	o, b := store.NewObservationMemoryStore(), store.NewBaselineMemoryStore()
	s, err := New(ctx, path, o, b)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC()
	s.ObservedSource("192.168.1.55", at)
	s.ObservedSource("192.168.1.55", at.Add(-time.Hour))
	for i := 1; i <= 2; i++ {
		if err = s.Enrich(ctx, discovery.Evidence{IP: "192.168.1.55", Checked: at.Add(time.Duration(i) * time.Minute), PresenceChecked: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = New(ctx, path, o, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	id := s.DeviceProfile("192.168.1.55")
	if !id.LastTrafficAt.Equal(at) || id.PresenceMisses != 2 {
		t.Fatalf("lost presence: %+v", id)
	}
	if err = s.Enrich(ctx, discovery.Evidence{IP: id.IP, Checked: at.Add(3 * time.Minute), PresenceChecked: true, Reachable: true}); err != nil {
		t.Fatal(err)
	}
	id = s.DeviceProfile(id.IP)
	if id.PresenceMisses != 0 || !id.DiscoveredAt.Equal(at.Add(3*time.Minute)) {
		t.Fatalf("reply did not recover: %+v", id)
	}
}

func TestSourcePresenceRejectsResetHistory(t *testing.T) {
	s, err := New(context.Background(), "", store.NewObservationMemoryStore(), store.NewBaselineMemoryStore())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cutoff := time.Now().UTC()
	s.state.ResetAt = cutoff
	s.ObservedSource("192.168.1.55", cutoff.Add(-time.Second))
	if s.DeviceProfile("192.168.1.55").IP != "" {
		t.Fatal("pre-reset source returned")
	}
	s.ObservedSource("192.168.1.55", cutoff)
	if !s.DeviceProfile("192.168.1.55").LastTrafficAt.Equal(cutoff) {
		t.Fatal("new source was lost")
	}
}
