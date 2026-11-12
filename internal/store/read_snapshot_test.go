package store

import (
	"context"
	"path/filepath"
	"project-sentinel/internal/core"
	"testing"
	"time"
)

func TestAuditSnapshotRemainsStableDuringWrites(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "snapshot.db")
	o, err := OpenSQLiteObservationStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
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
	at := time.Now().UTC()
	sample := core.Observation{DeviceID: "known", Destination: "peer", Protocol: "https", Bytes: 100, ObservedAt: at}
	if err = o.SaveObservations(ctx, []core.Observation{sample}); err != nil {
		t.Fatal(err)
	}
	base := baselineSample("known")
	base.Version = "old"
	if err = b.Save(ctx, base); err != nil {
		t.Fatal(err)
	}
	finding, err := core.NewBehavioralChange("finding", "known", "Change", core.RiskLow, []core.Observation{sample}, at)
	if err != nil {
		t.Fatal(err)
	}
	if err = c.Save(ctx, finding); err != nil {
		t.Fatal(err)
	}
	if _, err = o.db.ExecContext(ctx, `CREATE TABLE live_learning_state(id INTEGER PRIMARY KEY,payload TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err = o.db.ExecContext(ctx, `INSERT INTO live_learning_state VALUES(1,'{"identities":{"known":{"name":"Old label"}}}')`); err != nil {
		t.Fatal(err)
	}
	err = o.WithReadSnapshot(ctx, func(r core.AuditReader) error {
		before, err := r.ListObservations(ctx, "known", at.Add(-time.Second), at.Add(time.Hour))
		if err != nil {
			return err
		}
		if err = o.SaveObservations(ctx, []core.Observation{sample}); err != nil {
			return err
		}
		if _, err = o.db.ExecContext(ctx, `UPDATE live_learning_state SET payload='{"identities":{"known":{"label":"New label"}}}' WHERE id=1`); err != nil {
			return err
		}
		base.Version = "new"
		if err = b.Save(ctx, base); err != nil {
			return err
		}
		if _, err = c.UpdateStatus(ctx, "finding", core.StatusExplained, at.Add(time.Minute)); err != nil {
			return err
		}
		after, err := r.ListObservations(ctx, "known", at.Add(-time.Second), at.Add(time.Hour))
		if err != nil {
			return err
		}
		snapshotBase, err := r.GetCurrent(ctx, "known")
		if err != nil {
			return err
		}
		snapshotFinding, err := r.Get(ctx, "finding")
		if err != nil {
			return err
		}
		name, _, _ := r.DeviceIdentity("known")
		if name != "Old label" {
			t.Fatalf("mixed label generation: %s", name)
		}
		if len(before) != 1 || len(after) != 1 || snapshotBase.Version != "old" || snapshotFinding.Status != core.StatusDetected {
			t.Fatalf("mixed database generations: %v %v %v", after, snapshotBase, snapshotFinding)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	latest, _ := o.ListObservations(ctx, "known", at.Add(-time.Second), at.Add(time.Hour))
	if len(latest) != 2 {
		t.Fatal("concurrent write did not commit")
	}
}
