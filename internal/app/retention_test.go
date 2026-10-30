package app

import (
	"context"
	"io"
	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
	"testing"
	"time"
)

func TestRetentionWorkerHonorsDisabledAndPeriodicPolicy(t *testing.T) {
	for _, days := range []int{0, 30} {
		s := store.NewObservationMemoryStore()
		ctx, cancel := context.WithCancel(context.Background())
		a, err := New(config.Config{RetentionDays: days, RetentionInterval: 5 * time.Millisecond}, WithObservationStore(s))
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		obs := core.Observation{DeviceID: "test", Destination: "peer", Protocol: "tcp", Bytes: 1, Connections: 1, ObservedAt: time.Now().Add(-60 * 24 * time.Hour)}
		if err := s.SaveObservations(ctx, []core.Observation{obs}); err != nil {
			cancel()
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { defer close(done); a.RunRetention(ctx, io.Discard) }()
		if days == 0 {
			<-done
			items, _ := s.ListDevices(ctx)
			if len(items) != 1 {
				t.Fatal("disabled retention deleted data")
			}
		} else {
			deadline := time.After(time.Second)
			for {
				items, _ := s.ListDevices(ctx)
				if len(items) == 0 {
					break
				}
				select {
				case <-deadline:
					cancel()
					t.Fatal("retention did not run")
				case <-time.After(time.Millisecond):
				}
			}
			s.SaveObservations(ctx, []core.Observation{obs})
			deadline = time.After(time.Second)
			for {
				items, _ := s.ListDevices(ctx)
				if len(items) == 0 {
					break
				}
				select {
				case <-deadline:
					cancel()
					t.Fatal("retention did not recur")
				case <-time.After(time.Millisecond):
				}
			}
		}
		cancel()
		<-done
		a.Close()
	}
}
