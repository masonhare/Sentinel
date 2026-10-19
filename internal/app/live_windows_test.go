package app

import (
	"context"
	"project-sentinel/internal/core"
	"project-sentinel/internal/detect"
	"project-sentinel/internal/learning"
	"project-sentinel/internal/store"
	"testing"
	"time"
)

func TestLiveLastActiveWindowIsAnalyzedAfterCaptureBecomesIdle(t *testing.T) {
	ctx := context.Background()
	observations := store.NewObservationMemoryStore()
	baselines := store.NewBaselineMemoryStore()
	live, err := learning.New(ctx, "", observations, baselines)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	start := time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)
	for i := 0; i <= 30; i += 2 {
		if err := live.Heartbeat(ctx, "run", start.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	b := core.BaselineSnapshot{DeviceID: "sensor", Version: "approved", LearnedFrom: start.Add(-time.Hour), LearnedUntil: start, BuiltAt: start, MeasurementWindow: 10 * time.Second, NormalVolume: core.ByteRange{Max: 100}, NormalConnections: core.ConnectionRange{Max: 10}, NormalDestinations: []string{"known"}, NormalActivity: []core.DailyActivityWindow{{End: 24 * time.Hour}}}
	if err := baselines.Save(ctx, b); err != nil {
		t.Fatal(err)
	}
	d, err := detect.New(baselines, detect.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{liveLearning: live, observationStore: observations, baselineStore: baselines, changeStore: store.NewChangeMemoryStore(), detector: d, streamingPersists: true}
	item := core.Observation{DeviceID: "sensor", Destination: "unexpected", Protocol: "udp", Bytes: 10, Connections: 1, ObservedAt: start.Add(time.Second)}
	if err := observations.SaveObservations(ctx, []core.Observation{item}); err != nil {
		t.Fatal(err)
	}
	changes, err := a.detectWindows(ctx, []core.Observation{item}, start.Add(5*time.Second))
	if err != nil || len(changes) != 0 {
		t.Fatalf("open bucket: %+v %v", changes, err)
	}
	changes, err = a.detectWindows(ctx, nil, start.Add(30*time.Second))
	if err != nil || len(changes) != 1 || changes[0].DetectedBaseline.Version != "approved" {
		t.Fatalf("idle final bucket lost: %+v %v", changes, err)
	}
	changes, err = a.detectWindows(ctx, nil, start.Add(40*time.Second))
	if err != nil || len(changes) != 0 {
		t.Fatalf("completed bucket repeated: %+v %v", changes, err)
	}
}
