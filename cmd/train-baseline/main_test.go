package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"project-sentinel/internal/baseline"
	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
)

func TestTrainCommandPersistsSelectedDevice(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "train.db")
	start := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	observations, err := store.OpenSQLiteObservationStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := observations.SaveObservations(ctx, []core.Observation{{DeviceID: "laptop", Destination: "example.net", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: start}}); err != nil {
		t.Fatal(err)
	}
	observations.Close()
	var out, stderr bytes.Buffer
	args := []string{"-db", path, "-start", "2026-10-01T09:00:00Z", "-end", "2026-10-01T10:00:00Z", "-device", "laptop"}
	if err := run(ctx, args, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	var report baseline.TrainingReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Trained) != 1 || report.Trained[0] != "laptop" {
		t.Fatalf("bad report: %s", out.String())
	}
	snapshots, err := store.OpenSQLiteBaselineStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshots.Close()
	saved, err := snapshots.GetCurrent(ctx, "laptop")
	if err != nil || saved.NormalVolume.Max != 100 {
		t.Fatalf("baseline not persisted: %+v %v", saved, err)
	}
}
func TestTrainCommandRequiresExplicitWindowAndDatabase(t *testing.T) {
	t.Setenv("SENTINEL_DATABASE_PATH", "")
	for _, args := range [][]string{nil, {"-start", "bad", "-end", "bad"}, {"-start", "2026-10-01T10:00:00Z", "-end", "2026-10-01T09:00:00Z"}, {"-start", "2026-10-01T09:00:00Z", "-end", "2026-10-01T10:00:00Z"}} {
		var out, stderr bytes.Buffer
		if err := run(context.Background(), args, &out, &stderr); err == nil {
			t.Fatalf("accepted invalid args: %v", args)
		}
	}
}
