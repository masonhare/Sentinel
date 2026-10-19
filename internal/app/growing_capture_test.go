package app_test

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
)

func TestGrowingCaptureAppPersistsOnceAndAccumulatesDetection(t *testing.T) {
	for _, sqlite := range []bool{false, true} {
		t.Run(map[bool]string{false: "memory", true: "sqlite"}[sqlite], func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
			pkt := makeTestTCPPacket(net.ParseIP("192.168.1.50"), net.ParseIP("8.8.8.8"), 50000, 443, 100)
			fullPath := writeTestPCAPFile(t, [][]byte{pkt, pkt}, []time.Time{now, now.Add(time.Second)})
			data, err := os.ReadFile(fullPath)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "growing.pcap")
			if err := os.WriteFile(path, data[:24], 0600); err != nil {
				t.Fatal(err)
			}
			cfg := config.Config{ServiceName: "sentinel", Environment: "test", CollectorSource: "pcap", PCAPPath: path, PCAPStream: true, StreamFlushInterval: 10 * time.Millisecond}
			if sqlite {
				cfg.DatabasePath = filepath.Join(t.TempDir(), "live.db")
			}
			a := newTestApp(t, cfg)
			b := core.BaselineSnapshot{DeviceID: "192.168.1.50", LearnedFrom: now.Add(-time.Hour), LearnedUntil: now, BuiltAt: now, MeasurementWindow: time.Hour, NormalVolume: core.ByteRange{Min: 0, Max: 100}, NormalDestinations: []string{"8.8.8.8"}, NormalActivity: []core.DailyActivityWindow{{Start: 0, End: 24 * time.Hour}}}
			if err := a.BaselineStore().Save(ctx, b); err != nil {
				t.Fatal(err)
			}
			if err := a.Run(ctx, io.Discard); err != nil {
				t.Fatal(err)
			}
			writer, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			defer writer.Close()
			waitCount := func(want int) {
				t.Helper()
				deadline := time.Now().Add(3 * time.Second)
				for time.Now().Before(deadline) {
					obs, err := a.ObservationStore().ListObservations(ctx, b.DeviceID, now, now.Add(time.Hour))
					if err != nil {
						t.Fatal(err)
					}
					if len(obs) == want {
						return
					}
					time.Sleep(10 * time.Millisecond)
				}
				t.Fatalf("did not ingest %d observations", want)
			}
			end := 24 + 16 + len(pkt)
			if _, err := writer.Write(data[24:end]); err != nil {
				t.Fatal(err)
			}
			waitCount(1)
			// Give the collector time to publish the persisted batch to Collect().
			time.Sleep(40 * time.Millisecond)
			changes, err := a.RunCycle(ctx, time.Time{}, time.Time{}, time.Time{})
			if err != nil {
				t.Fatal(err)
			}
			if len(changes) != 0 {
				t.Fatalf("one packet should not exceed 3x volume: %+v", changes)
			}
			waitCount(1) // RunCycle must not persist the flushed batch again.
			if _, err := writer.Write(data[end:]); err != nil {
				t.Fatal(err)
			}
			waitCount(2)
			time.Sleep(40 * time.Millisecond)
			changes, err = a.RunCycle(ctx, time.Time{}, time.Time{}, time.Time{})
			if err != nil {
				t.Fatal(err)
			}
			if len(changes) != 1 || len(changes[0].Evidence) != 2 {
				t.Fatalf("expected cumulative volume finding with two observations: %+v", changes)
			}
			obs, err := a.ObservationStore().ListObservations(ctx, b.DeviceID, now, now.Add(time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			var total int64
			for _, o := range obs {
				total += o.Bytes
			}
			if len(obs) != 2 || total != int64(2*len(pkt)) {
				t.Fatalf("double-counted capture: count=%d bytes=%d", len(obs), total)
			}
			cancel()
		})
	}
}
