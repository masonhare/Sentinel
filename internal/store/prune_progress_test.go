package store

import (
	"context"
	"path/filepath"
	"project-sentinel/internal/core"
	"testing"
	"time"
)

func TestPruneProgressReportsCommittedBatches(t *testing.T) {
	ctx := context.Background()
	s, err := OpenSQLiteObservationStore(ctx, filepath.Join(t.TempDir(), "progress.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	observations := []core.Observation{}
	for i := 0; i < 5; i++ {
		observations = append(observations, core.Observation{DeviceID: "device", Destination: "peer", Protocol: "tcp", Bytes: 1, Connections: 1, ObservedAt: now.Add(-48*time.Hour + time.Duration(i)*time.Second)})
	}
	if err = s.SaveObservations(ctx, observations); err != nil {
		t.Fatal(err)
	}
	var counts []int64
	result, err := s.PruneBeforeWithProgress(ctx, now.Add(-24*time.Hour), 2, false, func(p PruneResult) {
		counts = append(counts, p.Deleted)
		var remaining int64
		if e := s.db.QueryRow(`SELECT count(*) FROM observations`).Scan(&remaining); e != nil {
			t.Error(e)
		} else if remaining != 5-p.Deleted {
			t.Error("uncommitted progress", p.Deleted, remaining)
		}
	})
	if err != nil || result.Deleted != 5 || len(counts) != 4 || counts[0] != 0 || counts[1] != 2 || counts[2] != 4 || counts[3] != 5 {
		t.Fatal(result, counts, err)
	}
}
