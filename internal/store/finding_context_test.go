package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func TestFindingRetainsDetectionBaselineAcrossReviewReopenAndRetraining(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "finding.db")
	for _, disk := range []bool{false, true} {
		t.Run(map[bool]string{false: "memory", true: "sqlite"}[disk], func(t *testing.T) {
			var changes core.ChangeStore = NewChangeMemoryStore()
			var baselines core.BaselineStore = NewBaselineMemoryStore()
			if disk {
				c, err := OpenSQLiteChangeStore(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				defer c.Close()
				b, err := OpenSQLiteBaselineStore(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				defer b.Close()
				changes, baselines = c, b
			}
			old := baselineSample("device")
			old.Version = "approved-1"
			if err := baselines.Save(ctx, old); err != nil {
				t.Fatal(err)
			}
			o := core.Observation{DeviceID: "device", Destination: "new.example", Protocol: "https", Bytes: 1000, Connections: 1, ObservedAt: time.Now().UTC()}
			finding, err := core.NewBehavioralChange("new-destination-versioned", "device", "New destination", core.RiskMedium, []core.Observation{o}, o.ObservedAt)
			if err != nil {
				t.Fatal(err)
			}
			finding.DetectedBaseline = &old
			if err := changes.Save(ctx, finding); err != nil {
				t.Fatal(err)
			}
			old.NormalDestinations[0] = "caller-mutated"
			finding.DetectedBaseline.Version = "caller-mutated"
			newer := baselineSample("device")
			newer.Version = "approved-2"
			newer.NormalVolume.Max = 9999
			if err := baselines.Save(ctx, newer); err != nil {
				t.Fatal(err)
			}
			if _, err := changes.UpdateStatus(ctx, finding.ID, core.StatusExplained, o.ObservedAt.Add(time.Second)); err != nil {
				t.Fatal(err)
			}
			if disk {
				c := changes.(*SQLiteChangeStore)
				if err := c.Close(); err != nil {
					t.Fatal(err)
				}
				c, err = OpenSQLiteChangeStore(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				defer c.Close()
				changes = c
			}
			got, err := changes.Get(ctx, finding.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.DetectedBaseline == nil || got.DetectedBaseline.Version != "approved-1" || got.DetectedBaseline.NormalVolume.Max != 100 || got.Status != core.StatusExplained || got.DetectedBaseline.NormalDestinations[0] == "caller-mutated" {
				t.Fatalf("lost historical baseline: %+v", got)
			}
			list, err := changes.List(ctx)
			if err != nil || len(list) != 1 || list[0].DetectedBaseline.Version != "approved-1" {
				t.Fatalf("list lost context: %+v %v", list, err)
			}
		})
	}
}
