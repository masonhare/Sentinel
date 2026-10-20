package learning

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
)

type pausedHistory struct {
	core.ObservationStore
	entered chan struct{}
	release chan struct{}
	lists   atomic.Int32
}

func (p *pausedHistory) ListDevices(ctx context.Context) ([]core.DeviceTraffic, error) {
	p.lists.Add(1)
	return p.ObservationStore.ListDevices(ctx)
}
func (p *pausedHistory) ListObservations(ctx context.Context, id string, start, end time.Time) ([]core.Observation, error) {
	select {
	case p.entered <- struct{}{}:
	default:
	}
	select {
	case <-p.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return p.ObservationStore.ListObservations(ctx, id, start, end)
}

func learningWithHistory(t *testing.T) (*Service, *pausedHistory, time.Time) {
	t.Helper()
	start := time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)
	p := &pausedHistory{ObservationStore: store.NewObservationMemoryStore(), entered: make(chan struct{}, 1), release: make(chan struct{})}
	items := []core.Observation{}
	for device := 1; device <= 3; device++ {
		for bucket := 0; bucket < 8; bucket++ {
			items = append(items, core.Observation{DeviceID: fmt.Sprintf("192.168.1.%d", device), Destination: "1.1.1.1", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: start.Add(time.Duration(bucket*10+1) * time.Second)})
		}
	}
	if err := p.SaveObservations(context.Background(), items); err != nil {
		t.Fatal(err)
	}
	s, err := New(context.Background(), "", p, store.NewBaselineMemoryStore())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	s.state.Session = &Session{ID: "training", Start: start, Mode: "demo", Phase: "learning"}
	s.state.Coverage = []Coverage{{Start: start, End: start.Add(90 * time.Second), RunID: "capture"}}
	s.lastHeartbeat, s.runID = start.Add(90*time.Second), "capture"
	return s, p, start.Add(90 * time.Second)
}

func TestHistoricalLearningDoesNotBlockCaptureAndInventory(t *testing.T) {
	for _, action := range []string{"status", "review"} {
		t.Run(action, func(t *testing.T) {
			s, p, now := learningWithHistory(t)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() {
				if action == "status" {
					_, err := s.Status(ctx, now)
					done <- err
				} else {
					done <- s.Review(ctx, now)
				}
			}()
			select {
			case <-p.entered:
			case <-ctx.Done():
				t.Fatal("history query did not start")
			}
			responsive := make(chan error, 1)
			go func() {
				s.ObservedSource("192.168.1.1", now)
				s.DeviceProfiles()
				responsive <- s.Heartbeat(ctx, "capture", now.Add(2*time.Second))
			}()
			select {
			case err := <-responsive:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(time.Second):
				close(p.release)
				<-done
				t.Fatal("historical query blocked capture/inventory")
			}
			close(p.release)
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if n := p.lists.Load(); n > 2 {
				t.Fatalf("inventory rescanned per device: %d reads", n)
			}
			if !s.lastHeartbeat.Equal(now.Add(2*time.Second)) || s.DeviceProfile("192.168.1.1").LastTrafficAt != now {
				t.Fatal("concurrent capture updates were lost")
			}
		})
	}
}

func TestReviewDoesNotPublishAfterConcurrentCancel(t *testing.T) {
	s, p, now := learningWithHistory(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Review(ctx, now) }()
	select {
	case <-p.entered:
	case <-ctx.Done():
		t.Fatal("history query did not start")
	}
	cancelled := make(chan error, 1)
	go func() { cancelled <- s.Cancel(ctx) }()
	select {
	case err := <-cancelled:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(time.Second):
		close(p.release)
		<-done
		t.Fatal("cancel blocked behind review")
	}
	close(p.release)
	if err := <-done; !errors.Is(err, ErrConflict) {
		t.Fatalf("stale review: %v", err)
	}
	if s.state.Session != nil || len(s.state.Candidates) != 0 {
		t.Fatal("cancelled candidates were published")
	}
}

func TestIndexedDomainsPreservesClientTimeAndAliasMatching(t *testing.T) {
	now := time.Now().UTC()
	state := State{Aliases: map[string]string{"alias": "device"}}
	for i := 0; i < 200; i++ {
		state.DNS = append(state.DNS, DNSBinding{ClientIP: []string{"alias", "device", "other"}[i%3], Address: fmt.Sprintf("1.1.1.%d", i%5), Name: fmt.Sprintf("name-%d", i), Seen: now.Add(time.Duration(i/2) * time.Second), Expires: now.Add(time.Duration(i/2+i%11) * time.Second)})
	}
	resolve := indexedDomains(state)
	for _, device := range []string{"device", "other", "unknown"} {
		for address := 0; address < 6; address++ {
			for second := -1; second < 120; second++ {
				peer, at := fmt.Sprintf("1.1.1.%d", address), now.Add(time.Duration(second)*time.Second)
				if got, want := resolve(device, peer, at), domain(state, device, peer, at); got != want {
					t.Fatalf("%s %s at %d: got %q want %q", device, peer, second, got, want)
				}
			}
		}
	}
}
