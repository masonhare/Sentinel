package app_test

import (
	"context"
	"testing"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/learning"
)

func TestLiveLearningDomainContextAndHistoricalFindingVersion(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()
	cfg.CollectorSource = "pcap"
	cfg.PCAPStream = true
	cfg.PCAPPath = writeTestPCAPFile(t, nil, nil)
	cfg.CaptureToken = "local-test-token"
	a := newTestApp(t, cfg)
	now := time.Now().UTC().Truncate(time.Minute)
	b := core.BaselineSnapshot{DeviceID: "192.168.1.10", Version: "approved-one", LearnedFrom: now.Add(-time.Hour), LearnedUntil: now, BuiltAt: now, MeasurementWindow: time.Minute, NormalVolume: core.ByteRange{Min: 0, Max: 100}, NormalConnections: core.ConnectionRange{Min: 0, Max: 10}, NormalDestinations: []string{"1.1.1.1"}, NormalDomains: []string{"updates.example"}, NormalActivity: []core.DailyActivityWindow{{Start: 0, End: 24 * time.Hour}}}
	if err := a.BaselineStore().Save(ctx, b); err != nil {
		t.Fatal(err)
	}
	a.Learning().DNS(learning.DNSBinding{ClientIP: b.DeviceID, Address: "2.2.2.2", Name: "updates.example", Seen: now, Expires: now.Add(time.Minute)})
	o := core.Observation{DeviceID: b.DeviceID, Destination: "2.2.2.2", Protocol: "https", Bytes: 10, Connections: 1, ObservedAt: now.Add(time.Second)}
	changes, err := a.DetectChanges(ctx, []core.Observation{o, o}, now, now.Add(time.Minute), now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 0 {
		t.Fatalf("known correlated domain raised an address-only deviation: %+v", changes)
	}
	o.Destination = "3.3.3.3"
	changes, err = a.DetectChanges(ctx, []core.Observation{o}, now, now.Add(time.Minute), now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].DetectedBaseline.Version != "approved-one" {
		t.Fatalf("missing provenance: %+v", changes)
	}
	oldID := changes[0].ID
	b.Version = "approved-two"
	b.NormalVolume.Max = 200
	if err := a.BaselineStore().Save(ctx, b); err != nil {
		t.Fatal(err)
	}
	changes, err = a.DetectChanges(ctx, []core.Observation{o}, now, now.Add(time.Minute), now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].ID == oldID {
		t.Fatal("different approved versions reused a finding ID")
	}
	historical, err := a.ChangeStore().Get(ctx, oldID)
	if err != nil || historical.DetectedBaseline.Version != "approved-one" {
		t.Fatal("historical baseline changed after replacement")
	}
}

func TestInitialLearningDoesNotEmitMissingBaselineFindings(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()
	cfg.CollectorSource = "pcap"
	cfg.PCAPStream = true
	cfg.PCAPPath = writeTestPCAPFile(t, nil, nil)
	cfg.CaptureToken = "local-test-token"
	a := newTestApp(t, cfg)
	now := time.Now().UTC()
	if err := a.Learning().Heartbeat(ctx, "capture", now); err != nil {
		t.Fatal(err)
	}
	if ok, err := a.Learning().CanAnalyze(ctx, "unknown-device"); err != nil || ok {
		t.Fatalf("untrained device was analyzed: %v %v", ok, err)
	}
	if err := a.Learning().Start(ctx, "demo", now); err != nil {
		t.Fatal(err)
	}
	if ok, err := a.Learning().CanAnalyze(ctx, "unknown-device"); err != nil || ok {
		t.Fatalf("learning emitted an unsupported baseline deviation: %v %v", ok, err)
	}
}
