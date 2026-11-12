package discovery

import (
	"context"
	"net"
	"project-sentinel/internal/core"
	"testing"
	"time"
)

type engineDevices []core.DeviceTraffic

func (d engineDevices) ListDevices(context.Context) ([]core.DeviceTraffic, error) { return d, nil }

type engineSink struct {
	saved  chan Evidence
	states chan EngineStatus
}

func (s engineSink) Enrich(_ context.Context, e Evidence) error { s.saved <- e; return nil }
func (s engineSink) DiscoveryState(state EngineStatus) {
	if s.states != nil {
		s.states <- state
	}
}

func TestIdentificationDoesNotWaitForSubnetSweep(t *testing.T) {
	for _, subnet := range []string{"192.168.12.0/24", "10.32.4.0/24", "172.20.8.0/24"} {
		t.Run(subnet, func(t *testing.T) {
			_, network, _ := net.ParseCIDR(subnet)
			ip := append(net.IP(nil), network.IP.To4()...)
			ip[3] = 23
			local := append(net.IP(nil), ip...)
			local[3] = 24
			sink := engineSink{saved: make(chan Evidence, 8), states: make(chan EngineStatus, 32)}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			finished := make(chan struct{})
			sweeping := make(chan struct{})
			go func() {
				defer close(finished)
				runEngine(ctx, engineDevices{{DeviceID: ip.String(), LastSeen: time.Now()}}, sink, engineDeps{
					networks:  func() []*net.IPNet { return []*net.IPNet{network} },
					neighbors: func(context.Context) map[string]string { return nil },
					local: func(context.Context, []*net.IPNet) []Evidence {
						return localEvidence(map[string]LocalInterface{local.String(): {Name: "test-host", MAC: "00:11:22:33:44:55"}}, []*net.IPNet{network}, Fingerprint{Engine: "native", LocalCategory: "Laptop"}, time.Now())
					},
					sweep: func(ctx context.Context, _ []string) []Evidence { close(sweeping); <-ctx.Done(); return nil },
					probe: func(_ context.Context, target string) Evidence {
						return Evidence{IP: target, Checked: time.Now(), Fingerprint: Fingerprint{Engine: "native", DeviceType: "urn:schemas-upnp-org:device:MediaRenderer:1"}}
					},
					interval: time.Hour,
				})
			}()
			first := <-sink.saved
			if first.IP != local.String() || Classify(first.Name, first.Fingerprint, nil, "").Group != "Computers" {
				t.Fatalf("local identity not published first: %+v", first)
			}
			select {
			case <-sweeping:
			case <-time.After(time.Second):
				t.Fatal("sweep not started")
			}
			select {
			case e := <-sink.saved:
				if e.IP != ip.String() || e.Fingerprint.DeviceType == "" {
					t.Fatalf("missing known-device probe: %+v", e)
				}
			case <-time.After(time.Second):
				t.Fatal("blocked sweep delayed identification")
			}
			cancel()
			select {
			case <-finished:
			case <-time.After(time.Second):
				t.Fatal("discovery did not stop")
			}
			close(sink.states)
			active, complete := false, false
			for state := range sink.states {
				if state.BatchCompleted > state.BatchTotal || state.BatchCompleted < 0 {
					t.Fatalf("invalid progress: %+v", state)
				}
				if len(state.ActiveTargets) == 1 && state.ActiveTargets[0] == ip.String() {
					active = true
				}
				if state.BatchTotal == 1 && state.BatchCompleted == 1 {
					complete = true
				}
			}
			if !active || !complete {
				t.Fatalf("progress missing: active=%v complete=%v", active, complete)
			}
		})
	}
}

func TestLocalEvidenceOnlyUsesAssignedOnLinkInterfaces(t *testing.T) {
	_, network, _ := net.ParseCIDR("10.55.0.0/24")
	evidence := localEvidence(map[string]LocalInterface{
		"10.55.0.7": {Name: "local", MAC: "00:11:22:33:44:55"},
		"10.56.0.7": {Name: "other", MAC: "00:11:22:33:44:66"},
	}, []*net.IPNet{network}, Fingerprint{Engine: "native", LocalCategory: "Computer"}, time.Now())
	if len(evidence) != 1 || evidence[0].IP != "10.55.0.7" || evidence[0].Fingerprint.LocalMAC != "00:11:22:33:44:55" {
		t.Fatalf("incorrect interface attribution: %+v", evidence)
	}
}

func TestSweepProgressAndFinishedResultRemainAvailable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, network, _ := net.ParseCIDR("10.80.0.0/24")
	sink := engineSink{saved: make(chan Evidence, 8), states: make(chan EngineStatus, 32)}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		runEngine(ctx, engineDevices{}, sink, engineDeps{
			networks:  func() []*net.IPNet { return []*net.IPNet{network} },
			local:     func(context.Context, []*net.IPNet) []Evidence { return nil },
			neighbors: func(context.Context) map[string]string { return nil },
			probe:     func(context.Context, string) Evidence { return Evidence{} },
			sweepProgress: func(_ context.Context, _ []string, progress func(int, int)) []Evidence {
				progress(0, 254)
				progress(128, 254)
				progress(254, 254)
				return []Evidence{{IP: "10.80.0.9", Reachable: true}}
			},
			interval: time.Hour,
		})
	}()
	seenPartial := false
	for {
		select {
		case state := <-sink.states:
			if state.SweepCompleted == 128 && state.SweepTotal == 254 {
				seenPartial = true
			}
			if !state.SweepRunning && !state.SweepFinishedAt.IsZero() {
				if !seenPartial || state.Hosts != 1 || state.SweepCompleted != 254 || state.SweepTotal != 254 {
					t.Fatalf("lost sweep result: %+v", state)
				}
				cancel()
				select {
				case <-finished:
				case <-time.After(time.Second):
					t.Fatal("did not stop")
				}
				return
			}
		case <-time.After(time.Second):
			t.Fatal("missing finished search status")
		}
	}
}
