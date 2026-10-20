package learning

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func TestLiveLearningTrainsOnlyCaptureLANHosts(t *testing.T) {
	s, p, now := learningWithHistory(t)
	close(p.release)
	_, v4, _ := net.ParseCIDR("192.168.1.0/24")
	_, v6, _ := net.ParseCIDR("fe80::/64")
	s.SetLANScope([]*net.IPNet{v4, v6})
	ctx := context.Background()
	for _, id := range []string{"8.8.8.8", "10.1.1.5", "0.0.0.0", "192.168.1.255", "fe80::5"} {
		for i := 0; i < 8; i++ {
			if err := p.SaveObservations(ctx, []core.Observation{{DeviceID: id, Destination: "1.1.1.1", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: now.Add(-89*time.Second + time.Duration(i)*10*time.Second)}}); err != nil {
				t.Fatal(err)
			}
		}
		s.Identity(id, "02:00:00:00:00:01", now)
	}
	status, err := s.Status(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Profiles) != 4 || len(status.UntrainedDevices) != 4 {
		t.Fatalf("expected three IPv4 hosts and one IPv6 host: %d profiles, %v untrained", len(status.Profiles), status.UntrainedDevices)
	}
	for _, p := range status.Profiles {
		if !s.inScope(p.DeviceID) {
			t.Fatalf("off-LAN candidate: %s", p.DeviceID)
		}
		if !p.Eligible {
			t.Fatalf("local candidate ineligible: %+v", p)
		}
	}
	if len(status.Identities) != 1 {
		t.Fatalf("off-LAN metadata exposed: %+v", status.Identities)
	}
	if err := s.Review(ctx, now); err != nil {
		t.Fatal(err)
	}
	if err := s.Approve(ctx, "fe80::5", now); err != nil {
		t.Fatal(err)
	}
	// Even an old, eligible saved candidate cannot bypass approval scope.
	s.state.Candidates = append(s.state.Candidates, Profile{DeviceID: "8.8.8.8", Eligible: true})
	if err := s.Approve(ctx, "8.8.8.8", now); !errors.Is(err, ErrInvalid) {
		t.Fatalf("external approval: %v", err)
	}
	status, err = s.Status(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range status.Profiles {
		if !s.inScope(p.DeviceID) {
			t.Fatal("saved off-LAN candidate exposed")
		}
	}
	stored, err := p.ListDevices(ctx)
	if err != nil || len(stored) != 8 {
		t.Fatal("scope changed stored history", len(stored), err)
	}
	s.SetLANScope(nil)
	status, err = s.Status(ctx, now)
	if err != nil || len(status.Profiles) != 0 || len(status.UntrainedDevices) != 0 || len(status.Versions) != 0 {
		t.Fatal("empty scope did not fail closed", err)
	}
}
