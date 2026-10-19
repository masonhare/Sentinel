package collect

import (
	"context"
	"errors"
	"net"
	"project-sentinel/internal/core"
	"testing"
	"time"
)

func TestRouterFeedExporterFilterAndPersistedNotifications(t *testing.T) {
	packet := buildNetFlowV5Packet([]netFlowV5TestRecord{{srcIP: net.ParseIP("192.168.1.10"), dstIP: net.ParseIP("8.8.8.8"), packets: 3, octets: 1234, dstPort: 443, proto: 6}})
	for _, exporter := range []string{"127.0.0.1", "192.168.99.1"} {
		t.Run(exporter, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			saved := make(chan []core.Observation, 4)
			l, err := NewNetFlowListener("127.0.0.1:0", WithNetFlowExporter(exporter), WithNetFlowNotifications(), WithNetFlowInterval(20*time.Millisecond), WithNetFlowFlush(func(_ context.Context, b []core.Observation) error { saved <- b; return nil }))
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			if err = l.Start(ctx); err != nil {
				t.Fatal(err)
			}
			conn, err := net.Dial("udp4", l.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if l.Status().ValidDatagrams != 0 || !l.Status().LastPersisted.IsZero() {
				t.Fatal("empty listener marked receiving")
			}
			_, _ = conn.Write([]byte{0, 5})
			_, _ = conn.Write(packet)
			deadline := time.Now().Add(2 * time.Second)
			for time.Now().Before(deadline) {
				s := l.Status()
				if s.ValidDatagrams+s.RejectedDatagrams >= 2 && (exporter != "127.0.0.1" || !s.LastPersisted.IsZero()) {
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
			s := l.Status()
			if exporter != "127.0.0.1" {
				if s.ValidDatagrams != 0 || s.RejectedDatagrams != 2 || !s.LastPersisted.IsZero() {
					t.Fatalf("untrusted exporter accepted: %+v", s)
				}
				return
			}
			if s.ValidDatagrams != 1 || s.RejectedDatagrams != 1 || s.Records != 1 || s.LastPersisted.IsZero() {
				t.Fatalf("feed diagnostics: %+v", s)
			}
			select {
			case batch := <-saved:
				if len(batch) != 1 || batch[0].Bytes != 1234 {
					t.Fatal(batch)
				}
			default:
				t.Fatal("reception claimed without persistence")
			}
			notifications, err := l.Collect(ctx)
			if err != nil || len(notifications) != 1 {
				t.Fatal(notifications, err)
			}
			if _, err = l.Collect(ctx); !errors.Is(err, ErrNoObservations) {
				t.Fatal("notification repeated", err)
			}
		})
	}
}

func TestRouterFeedPersistenceFailureIsVisible(t *testing.T) {
	l, _ := NewNetFlowListener("127.0.0.1:0", WithNetFlowNotifications(), WithNetFlowFlush(func(context.Context, []core.Observation) error { return errors.New("disk unavailable") }))
	item := core.Observation{DeviceID: "device", Destination: "remote", Protocol: "https", Bytes: 100, ObservedAt: time.Now()}
	if err := l.persisted(context.Background(), []core.Observation{item}); err == nil || !l.Status().PersistenceError || !l.Status().LastPersisted.IsZero() {
		t.Fatal("failed persistence marked healthy")
	}
	if _, err := l.Collect(context.Background()); err == nil {
		t.Fatal("collection hid persistence error")
	}
}
