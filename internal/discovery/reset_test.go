package discovery

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type resetSink struct {
	mu      sync.Mutex
	resetAt time.Time
	status  EngineStatus
	saved   []Evidence
}

func (s *resetSink) ResetAfter() time.Time { s.mu.Lock(); defer s.mu.Unlock(); return s.resetAt }
func (s *resetSink) DiscoveryState(v EngineStatus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v.ResetAt.Equal(s.resetAt) {
		s.status = v
	}
}
func (s *resetSink) Enrich(ctx context.Context, e Evidence) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() == nil && !e.Checked.Before(s.resetAt) {
		s.saved = append(s.saved, e)
	}
	return nil
}
func awaitSignal(t *testing.T, c <-chan struct{}) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(3 * time.Second):
		t.Fatal("discovery did not reach expected phase")
	}
}

func TestResetCancelsOldSweepAndProbesAndRestartsCounters(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, network, _ := net.ParseCIDR("10.70.4.0/24")
	sink := &resetSink{}
	firstSweep, secondSweep, firstProbe, secondProbe := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	var sweeps, probes atomic.Int32
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		runEngine(ctx, engineDevices{{DeviceID: "10.70.4.8"}}, sink, engineDeps{
			networks:  func() []*net.IPNet { return []*net.IPNet{network} },
			neighbors: func(context.Context) map[string]string { return nil },
			local:     func(context.Context, []*net.IPNet) []Evidence { return nil },
			sweepProgress: func(c context.Context, _ []string, progress func(int, int)) []Evidence {
				if sweeps.Add(1) == 1 {
					progress(190, 254)
					close(firstSweep)
					<-c.Done()
					progress(250, 254)
					return []Evidence{{IP: "10.70.4.99", Reachable: true}}
				}
				progress(0, 254)
				close(secondSweep)
				<-c.Done()
				return nil
			},
			probe: func(c context.Context, ip string) Evidence {
				if probes.Add(1) == 1 {
					close(firstProbe)
				} else {
					close(secondProbe)
				}
				<-c.Done()
				return Evidence{IP: ip, Checked: time.Now(), Name: "stale-after-cancellation"}
			}, interval: time.Hour,
		})
	}()
	awaitSignal(t, firstSweep)
	awaitSignal(t, firstProbe)
	cutoff := time.Now().UTC()
	sink.mu.Lock()
	sink.resetAt = cutoff
	sink.status = EngineStatus{ResetAt: cutoff, Stage: "resetting"}
	sink.saved = nil
	sink.mu.Unlock()
	awaitSignal(t, secondSweep)
	awaitSignal(t, secondProbe)
	sink.mu.Lock()
	status := sink.status
	saved := append([]Evidence(nil), sink.saved...)
	sink.mu.Unlock()
	if !status.ResetAt.Equal(cutoff) || status.SweepCompleted != 0 || status.ProbesCompleted != 0 || status.BatchCompleted != 0 || status.BatchTotal != 1 {
		t.Fatalf("old progress survived reset: %+v", status)
	}
	if len(saved) != 0 {
		t.Fatalf("canceled work restored metadata: %+v", saved)
	}
	cancel()
	awaitSignal(t, finished)
}
