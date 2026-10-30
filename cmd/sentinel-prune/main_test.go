package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
	"testing"
	"time"
)

func TestPruneCLIPreviewsThenAppliesOnlyToSelectedDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := store.OpenSQLiteObservationStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SaveObservations(ctx, []core.Observation{{DeviceID: "test", Destination: "peer", Protocol: "tcp", Bytes: 1, Connections: 1, ObservedAt: time.Now().Add(-60 * 24 * time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	for _, apply := range []bool{false, true} {
		args := []string{"-database", path, "-days", "30"}
		if apply {
			args = append(args, "-apply")
		}
		var out, errors bytes.Buffer
		if err := run(ctx, args, &out, &errors); err != nil {
			t.Fatal(err, errors.String())
		}
		var r store.PruneResult
		if err := json.Unmarshal(out.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		if r.DryRun == apply || (!apply && r.Deleted != 0) || (apply && r.Deleted != 1) {
			t.Fatal(r)
		}
	}
	var out bytes.Buffer
	if err := run(ctx, []string{"-database", filepath.Join(t.TempDir(), "missing.db"), "-apply"}, &out, &out); err == nil {
		t.Fatal("missing database accepted")
	}
}
