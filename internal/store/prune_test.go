package store

import (
	"context"
	"errors"
	"path/filepath"
	"project-sentinel/internal/core"
	"testing"
	"time"
)

func TestPruneBoundaryAndProtectedTables(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "prune.db")
	s, err := OpenSQLiteObservationStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	b, err := OpenSQLiteBaselineStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	c, err := OpenSQLiteChangeStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	cutoff := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	for _, at := range []time.Time{cutoff.Add(-time.Nanosecond), cutoff, cutoff.Add(time.Nanosecond)} {
		if err := s.SaveObservations(ctx, []core.Observation{{DeviceID: "test", Destination: "peer", Protocol: "tcp", Bytes: 1, Connections: 1, ObservedAt: at}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, sql := range []string{
		`INSERT INTO baseline_snapshots(device_id,format_version,snapshot_json) VALUES ('test',1,'{"saved":"baseline"}')`,
		`INSERT INTO behavioral_changes(id,device_id,summary,risk,status,created_at_unix_nano,updated_at_unix_nano,evidence_json,notes) VALUES ('finding','test','saved','high','reviewing',1,1,'[{"saved":"evidence"}]','review notes')`,
		`CREATE TABLE live_learning_state(id INTEGER PRIMARY KEY,payload TEXT)`,
		`INSERT INTO live_learning_state VALUES(1,'{"versions":["approved"],"identities":{"test":{"label":"keep"}}}')`,
		`INSERT INTO imported_batches VALUES('dedup')`,
	} {
		if _, err := s.db.ExecContext(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	before := map[string]string{}
	queries := map[string]string{"baseline": "SELECT snapshot_json FROM baseline_snapshots", "finding": "SELECT evidence_json||notes FROM behavioral_changes", "learning": "SELECT payload FROM live_learning_state", "imports": "SELECT fingerprint FROM imported_batches"}
	for k, q := range queries {
		var v string
		if err := s.db.QueryRow(q).Scan(&v); err != nil {
			t.Fatal(err)
		}
		before[k] = v
	}
	r, err := s.PruneBefore(ctx, cutoff, 1, true)
	if err != nil || r.Eligible != 1 || r.Deleted != 0 {
		t.Fatal(r, err)
	}
	r, err = s.PruneBefore(ctx, cutoff, 1, false)
	if err != nil || r.Deleted != 1 {
		t.Fatal(r, err)
	}
	items, err := s.ListObservations(ctx, "test", cutoff.Add(-time.Hour), cutoff.Add(time.Hour))
	if err != nil || len(items) != 2 || !items[0].ObservedAt.Equal(cutoff) {
		t.Fatal(items, err)
	}
	for k, q := range queries {
		var v string
		if err := s.db.QueryRow(q).Scan(&v); err != nil || v != before[k] {
			t.Fatal("protected history changed", k, err)
		}
	}
	d, err := s.StorageDiagnostics(ctx)
	if err != nil || d.Mode != "sqlite" || d.Rows["observations"] != 2 || d.Rows["behavioral_changes"] != 1 || d.DatabaseBytes == 0 {
		t.Fatal(d, err)
	}
}

func TestPruneCancellationAndConcurrentReader(t *testing.T) {
	ctx := context.Background()
	s, err := OpenSQLiteObservationStore(ctx, filepath.Join(t.TempDir(), "concurrent.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now().UTC()
	items := make([]core.Observation, 300)
	for i := range items {
		items[i] = core.Observation{DeviceID: "test", Destination: "peer", Protocol: "tcp", ObservedAt: now.Add(-time.Hour), Bytes: 1, Connections: 1}
	}
	if err := s.SaveObservations(ctx, items); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if r, err := s.PruneBefore(cancelled, now, 1, false); !errors.Is(err, context.Canceled) || r.Deleted != 0 {
		t.Fatal(r, err)
	}
	pruning, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan struct{})
	var result PruneResult
	var pruneErr error
	go func() { defer close(done); result, pruneErr = s.PruneBefore(pruning, now, 1, false) }()
	deadline := time.After(3 * time.Second)
	for {
		var n int
		if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM observations").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n < 300 {
			stop()
			break
		}
		select {
		case <-deadline:
			t.Fatal("prune did not progress")
		case <-time.After(time.Millisecond):
		}
	}
	<-done
	if !errors.Is(pruneErr, context.Canceled) || result.Deleted == 0 || result.Deleted >= 300 {
		t.Fatal(result, pruneErr)
	}
	// A new observation arriving after the cutoff is retained during a full run.
	items[0].ObservedAt = now.Add(time.Second)
	if err := s.SaveObservations(ctx, items[:1]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PruneBefore(ctx, now, 7, false); err != nil {
		t.Fatal(err)
	}
	remaining, err := s.ListDevices(ctx)
	if err != nil || len(remaining) != 1 || remaining[0].TotalBytes != 1 {
		t.Fatal(remaining, err)
	}
}
