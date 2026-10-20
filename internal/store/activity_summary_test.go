package store

import (
	"context"
	"fmt"
	"path/filepath"
	"project-sentinel/internal/core"
	"reflect"
	"testing"
	"time"
)

func TestActivitySummaryParityBoundariesAndTopDestinations(t *testing.T) {
	ctx := context.Background()
	sqlStore, err := OpenSQLiteObservationStore(ctx, filepath.Join(t.TempDir(), "activity.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqlStore.Close()
	memory := NewObservationMemoryStore()
	start := time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	obs := []core.Observation{}
	for i := 0; i < 60; i++ {
		obs = append(obs, core.Observation{DeviceID: "device-a", Destination: fmt.Sprintf("10.0.0.%d", i+1), Protocol: "https", Bytes: int64(i + 1), Connections: 1, ObservedAt: start.Add(time.Minute)})
	}
	obs = append(obs, core.Observation{DeviceID: "device-a", Destination: "dns", Protocol: "dns", Bytes: 100, Connections: 2, ObservedAt: start}, core.Observation{DeviceID: "device-a", Destination: "excluded", Protocol: "https", Bytes: 999, Connections: 1, ObservedAt: end}, core.Observation{DeviceID: "other", Destination: "excluded", Protocol: "https", Bytes: 999, Connections: 1, ObservedAt: start})
	for _, s := range []core.ObservationStore{memory, sqlStore} {
		if err = s.SaveObservations(ctx, obs); err != nil {
			t.Fatal(err)
		}
	}
	expected, err := core.SummarizeActivity(ctx, memory, "device-a", start, end)
	if err != nil {
		t.Fatal(err)
	}
	got, err := sqlStore.ActivitySummary(ctx, "device-a", start, end)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("SQL and memory differ: %v vs %v", got, expected)
	}
	if got.Observations != 61 || got.Bytes != 1930 || got.Connections != 62 || got.UniqueDestinations != 61 || len(got.Destinations) != 50 || got.Destinations[0].Name != "dns" {
		t.Fatalf("wrong totals: %+v", got)
	}
	empty, err := sqlStore.ActivitySummary(ctx, "missing", start, end)
	if err != nil || empty.Observations != 0 || len(empty.Protocols) != 0 {
		t.Fatalf("empty summary: %+v %v", empty, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = sqlStore.ActivitySummary(canceled, "device-a", start, end); err == nil {
		t.Fatal("canceled request succeeded")
	}
	if _, err = sqlStore.ActivitySummary(ctx, "device-a", end, start); err == nil {
		t.Fatal("invalid window accepted")
	}
}

func TestFindingSummariesPreserveDetailsAndOrdering(t *testing.T) {
	ctx := context.Background()
	sqlStore := newTestSQLiteChangeStore(t)
	for _, s := range []core.ChangeStore{NewChangeMemoryStore(), sqlStore} {
		at := time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)
		for _, id := range []string{"b", "a"} {
			c := newTestChange(t, id, at)
			c.Notes = "Investigation details"
			if err := s.Save(ctx, c); err != nil {
				t.Fatal(err)
			}
		}
		summaries, err := core.ListChangeSummaries(ctx, s)
		if err != nil {
			t.Fatal(err)
		}
		if len(summaries) != 2 || summaries[0].ID != "a" || len(summaries[0].Evidence) != 0 || summaries[0].DetectedBaseline != nil || summaries[0].Notes != "" {
			t.Fatalf("invalid summary: %+v", summaries)
		}
		full, err := s.Get(ctx, "a")
		if err != nil || len(full.Evidence) == 0 || full.Notes != "Investigation details" {
			t.Fatalf("detail lost: %+v %v", full, err)
		}
	}
}
