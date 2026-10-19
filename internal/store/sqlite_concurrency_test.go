package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func TestSQLiteBaselineReadDuringActiveCaptureWrite(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "capture.db")
	observations, err := OpenSQLiteObservationStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer observations.Close()
	baselines, err := OpenSQLiteBaselineStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer baselines.Close()
	if err := baselines.Save(ctx, baselineSample("known")); err != nil {
		t.Fatal(err)
	}
	// An exclusive writer blocked other-store reads in rollback-journal mode.
	if _, err := observations.db.ExecContext(ctx, "BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	defer observations.db.ExecContext(ctx, "ROLLBACK")
	if _, err := observations.db.ExecContext(ctx, `INSERT INTO observations(device_id,destination,protocol,bytes,connections,observed_at_unix_nano) VALUES ('known','example.com','https',100,1,1)`); err != nil {
		t.Fatal(err)
	}
	readCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if _, err := baselines.GetCurrent(readCtx, "known"); err != nil {
		t.Fatalf("baseline read blocked by active capture: %v", err)
	}
	if _, err := baselines.GetCurrent(readCtx, "new-device"); !errors.Is(err, core.ErrBaselineNotFound) {
		t.Fatalf("missing baseline lookup failed under capture write: %v", err)
	}
}

func TestSQLiteCaptureCommitWhileBaselineReaderActive(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "capture.db")
	baselines, err := OpenSQLiteBaselineStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer baselines.Close()
	observations, err := OpenSQLiteObservationStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer observations.Close()
	changes, err := OpenSQLiteChangeStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer changes.Close()
	if err := baselines.Save(ctx, baselineSample("known")); err != nil {
		t.Fatal(err)
	}
	reader, err := baselines.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Rollback()
	var count int
	if err := reader.QueryRowContext(ctx, "SELECT COUNT(*) FROM baseline_snapshots").Scan(&count); err != nil {
		t.Fatal(err)
	}
	writeCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	o := core.Observation{DeviceID: "known", Destination: "example.com", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: time.Now().UTC()}
	if err := observations.SaveImportedObservations(writeCtx, []core.Observation{o}); err != nil {
		t.Fatalf("capture commit blocked by reader: %v", err)
	}
	c, err := core.NewBehavioralChange("new-device-test", "known", "No baseline at detection", core.RiskMedium, []core.Observation{o}, o.ObservedAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := changes.Save(writeCtx, c); err != nil {
		t.Fatalf("finding commit blocked by reader: %v", err)
	}
	if err := reader.Commit(); err != nil {
		t.Fatal(err)
	}
}
