package discovery

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestSettingsRejectOffLinkAndInvalidScopes(t *testing.T) {
	_, network, _ := net.ParseCIDR("192.168.12.0/24")
	for _, scope := range []string{"", "192.168.12.0/25"} {
		v := DefaultSettings()
		v.CIDR = scope
		if err := v.Validate([]*net.IPNet{network}); err != nil {
			t.Fatal(err)
		}
	}
	for _, scope := range []string{"garbage", "8.8.8.0/24", "192.168.13.0/24", "192.168.0.0/16", "192.168.12.0/31", "::1/128"} {
		v := DefaultSettings()
		v.CIDR = scope
		if v.Validate([]*net.IPNet{network}) == nil {
			t.Fatal("accepted", scope)
		}
	}
	v := DefaultSettings()
	v.CIDR = ""
	v.SweepMinutes = 0
	if v.Validate(nil) == nil {
		t.Fatal("accepted invalid interval")
	}
	v = DefaultSettings()
	v.CIDR = ""
	v.RecheckMinutes = 0
	if v.Validate(nil) == nil {
		t.Fatal("accepted invalid recheck")
	}
}

type configurableSink struct {
	resetSink
	options Settings
}

func (s *configurableSink) DiscoverySettings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.options
}
func TestChangingDiscoverySettingsCancelsActiveIOAndUsesScope(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, network, _ := net.ParseCIDR("192.168.12.0/24")
	sink := &configurableSink{options: Settings{CIDR: "192.168.12.0/25", SweepMinutes: 30, RecheckMinutes: 15}}
	started, stopped := make(chan struct{}), make(chan struct{})
	var probeCount atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		runEngine(ctx, engineDevices{{DeviceID: "192.168.12.23"}, {DeviceID: "192.168.12.200"}}, sink, engineDeps{
			networks: func() []*net.IPNet { return []*net.IPNet{network} }, neighbors: func(context.Context) map[string]string { return nil }, local: func(context.Context, []*net.IPNet) []Evidence { return nil }, interval: time.Hour,
			sweep: func(c context.Context, scopes []string) []Evidence {
				if len(scopes) != 1 || scopes[0] != "192.168.12.0/25" {
					t.Error("wrong scope", scopes)
				}
				close(started)
				<-c.Done()
				close(stopped)
				return nil
			},
			probe: func(c context.Context, ip string) Evidence {
				if ip != "192.168.12.23" {
					t.Error("probed excluded host", ip)
				}
				probeCount.Add(1)
				return Evidence{IP: ip, Checked: time.Now()}
			},
		})
	}()
	awaitSignal(t, started)
	sink.mu.Lock()
	sink.options.PassiveOnly = true
	sink.mu.Unlock()
	awaitSignal(t, stopped)
	deadline := time.After(3 * time.Second)
	for {
		sink.mu.Lock()
		stage := sink.status.Stage
		sink.mu.Unlock()
		if stage == "passive" {
			break
		}
		select {
		case <-deadline:
			t.Fatal("passive mode not applied")
		case <-time.After(10 * time.Millisecond):
		}
	}
	before := probeCount.Load()
	cancel()
	awaitSignal(t, done)
	if probeCount.Load() != before {
		t.Fatal("probe ran in passive mode")
	}
}
func TestDiscoveryScheduleUsesSavedInterval(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, network, _ := net.ParseCIDR("192.168.12.0/24")
	sink := &configurableSink{options: Settings{SweepMinutes: 30, RecheckMinutes: 15}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		runEngine(ctx, engineDevices{}, sink, engineDeps{networks: func() []*net.IPNet { return []*net.IPNet{network} }, local: func(context.Context, []*net.IPNet) []Evidence { return nil }, sweep: func(context.Context, []string) []Evidence { return nil }, interval: time.Hour})
	}()
	deadline := time.After(3 * time.Second)
	for {
		sink.mu.Lock()
		state := sink.status
		sink.mu.Unlock()
		if !state.NextSweepAt.IsZero() {
			if state.NextSweepAt.Sub(state.SweepFinishedAt) != 30*time.Minute {
				t.Fatal("wrong schedule", state)
			}
			break
		}
		select {
		case <-deadline:
			t.Fatal("no schedule")
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	awaitSignal(t, done)
}
