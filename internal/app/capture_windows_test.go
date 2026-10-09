package app_test

import (
	"bytes"
	"context"
	"net"
	"project-sentinel/internal/app"
	"project-sentinel/internal/collect"
	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
	"testing"
	"time"
)

func TestCaptureSpanningHoursAndReplay(t *testing.T) {
	first := time.Date(2026, 10, 8, 9, 0, 0, 0, time.UTC)
	packets := [][]byte{
		makeTestTCPPacket(net.ParseIP("192.168.1.50"), net.ParseIP("93.184.216.34"), 54321, 443, 200),
		makeTestTCPPacket(net.ParseIP("192.168.1.50"), net.ParseIP("93.184.216.34"), 54321, 443, 200),
	}
	path := writeTestPCAPFile(t, packets, []time.Time{first, first.Add(2 * time.Hour)})
	cfg := testConfig()
	cfg.CollectorSource = "pcap"
	cfg.PCAPPath = path
	observations := store.NewObservationMemoryStore()
	application := newTestApp(t, cfg, app.WithObservationStore(observations))
	ctx := context.Background()
	if err := application.Run(ctx, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	changes, err := application.RunCycle(ctx, time.Time{}, time.Time{}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 2 {
		t.Fatalf("expected findings in both windows, got %d", len(changes))
	}
	devices, err := observations.ListDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].TotalConnections != 2 {
		t.Fatalf("replay inflated totals: %+v", devices)
	}
}

func TestAutomaticWindowsRespectDeviceBaselineDuration(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 10, 8, 9, 0, 0, 0, time.UTC)
	baselines := store.NewBaselineMemoryStore()
	snapshot := core.BaselineSnapshot{DeviceID: "a", LearnedFrom: start, LearnedUntil: start.Add(time.Hour), BuiltAt: start.Add(time.Hour), MeasurementWindow: 30 * time.Minute, NormalDestinations: []string{"example.net"}, NormalVolume: core.ByteRange{Max: 100}, NormalConnections: core.ConnectionRange{Max: 10}, NormalActivity: []core.DailyActivityWindow{{Start: 0, End: 24 * time.Hour}}}
	if err := baselines.Save(ctx, snapshot); err != nil {
		t.Fatal(err)
	}
	observations := []core.Observation{{DeviceID: "a", Destination: "example.net", Protocol: "https", Bytes: 200, Connections: 1, ObservedAt: start}, {DeviceID: "a", Destination: "example.net", Protocol: "https", Bytes: 200, Connections: 1, ObservedAt: start.Add(30 * time.Minute)}}
	application := newTestApp(t, testConfig(), app.WithBaselineStore(baselines), app.WithDetector(nil), app.WithCollector(collect.NewFixtureCollector(observations)))
	changes, err := application.RunCycle(ctx, time.Time{}, time.Time{}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 0 {
		t.Fatalf("separate half-hour totals should not produce a volume spike: %+v", changes)
	}
}
