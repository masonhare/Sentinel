package learning

import (
	"context"
	"net"
	"path/filepath"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/store"
	"testing"
	"time"
)

func TestDiscoverySettingsPersistAndRejectInvalidUpdates(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "settings.db")
	obs := store.NewObservationMemoryStore()
	base := store.NewBaselineMemoryStore()
	s, err := New(ctx, path, obs, base)
	if err != nil {
		t.Fatal(err)
	}
	_, network, _ := net.ParseCIDR("10.77.0.0/24")
	s.SetDiscoveryNetworks(func() []*net.IPNet { return []*net.IPNet{network} })
	options := discovery.Settings{CIDR: "10.77.0.7/25", SweepMinutes: 30, RecheckMinutes: 15, PassiveOnly: true}
	if err = s.SaveDiscoverySettings(ctx, options); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = New(ctx, path, obs, base)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	options.CIDR = "10.77.0.0/25"
	if s.DiscoverySettings() != options {
		t.Fatal("not durable", s.DiscoverySettings())
	}
	s.SetDiscoveryNetworks(func() []*net.IPNet { return []*net.IPNet{network} })
	bad := options
	bad.CIDR = "10.78.0.0/24"
	if s.SaveDiscoverySettings(ctx, bad) == nil || s.DiscoverySettings() != options {
		t.Fatal("invalid change applied")
	}
	status, err := s.Status(ctx, time.Now())
	if err != nil || status.DiscoveryOptions != options || len(status.DiscoveryNetworks) != 1 {
		t.Fatal("missing sync settings", status, err)
	}
}
func TestNetworkResetPreservesDiscoverySettings(t *testing.T) {
	ctx := context.Background()
	s, err := New(ctx, "", store.NewObservationMemoryStore(), store.NewBaselineMemoryStore())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.SetDiscoveryNetworks(func() []*net.IPNet { return nil })
	options := discovery.Settings{SweepMinutes: 60, RecheckMinutes: 30, PassiveOnly: true}
	if err = s.SaveDiscoverySettings(ctx, options); err != nil {
		t.Fatal(err)
	}
	if err = s.ResetNetwork(ctx, store.NewChangeMemoryStore(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if s.DiscoverySettings() != options {
		t.Fatal("reset removed settings")
	}
}
