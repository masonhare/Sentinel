package portal

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/learning"
	"project-sentinel/internal/store"
)

func TestResetRetriesPartialPortalTransitionAndPreservesOtherWorkspace(t *testing.T) {
	ctx := context.Background()
	identities := openTest(t)
	owner := registerTest(t, identities, "owner@example.test")
	ws := own(t, identities, owner)
	other := registerTest(t, identities, "other@example.test")
	otherWS := own(t, identities, other)
	key, err := identities.Pair(ctx, ws)
	if err != nil {
		t.Fatal(err)
	}
	invite, err := identities.Invite(ctx, ws, other.Email)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		ws string
		u  User
	}{{ws, owner}, {otherWS, other}} {
		if err = identities.Append(ctx, item.ws, "finding", item.u, "saved review", ""); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "replica.db")
	obs, err := store.OpenSQLiteObservationStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.Close()
	base, err := store.OpenSQLiteBaselineStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	changes, err := store.OpenSQLiteChangeStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer changes.Close()
	live, err := learning.New(ctx, path, obs, base)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	replica, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer replica.Close()
	if err = obs.SaveObservations(ctx, []core.Observation{{DeviceID: "old", Destination: "old.test", Protocol: "https", ObservedAt: time.Now(), Connections: 1}}); err != nil {
		t.Fatal(err)
	}
	if err = ApplyReplica(ctx, replica, SyncBatch{Sequence: 1}, "old"); err != nil {
		t.Fatal(err)
	}
	before := "2026-11-19T12:00:00Z"
	after := "2026-11-20T12:00:00Z"
	if _, err = identities.db.Exec(`UPDATE portal_collectors SET source='source',reset=? WHERE workspace=?`, before, ws); err != nil {
		t.Fatal(err)
	}
	server := New(identities, "setup", nil, nil)
	if err = server.queueNetworkReset(ctx, ws, Control{ID: "reset", Reset: before, Expires: time.Now().Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	proof, _ := json.Marshal(map[string]string{"resetAt": after})
	batch := SyncBatch{Source: "source", Reset: after, Sequence: 1, Results: []ControlResult{{ID: "reset", Code: 200, Body: proof}}}
	b := Backend{Replica: replica}
	// Replica commit succeeds, but simulate failure before central notes are cleared.
	if _, err = identities.db.Exec(`CREATE TRIGGER fail_reset BEFORE DELETE ON portal_events BEGIN SELECT RAISE(ABORT,'disk failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err = server.acceptNetworkGeneration(ctx, ws, "source", before, batch, b); err == nil {
		t.Fatal("expected interrupted reset")
	}
	if err = server.acceptNetworkGeneration(ctx, ws, "source", before, SyncBatch{Source: "source", Reset: before}, b); err == nil {
		t.Fatal("old generation accepted during interrupted reset")
	}
	if _, err = identities.db.Exec(`DROP TRIGGER fail_reset`); err != nil {
		t.Fatal(err)
	}
	if err = server.acceptNetworkGeneration(ctx, ws, "source", before, batch, b); err != nil {
		t.Fatal("reset recovery failed", err)
	}
	var n int
	replica.QueryRow(`SELECT count(*) FROM observations`).Scan(&n)
	if n != 0 {
		t.Fatal("old replica evidence survived")
	}
	events, err := identities.Events(ctx, ws, "finding")
	if err != nil || len(events) != 0 {
		t.Fatal("old notes survived", events, err)
	}
	events, err = identities.Events(ctx, otherWS, "finding")
	if err != nil || len(events) != 1 {
		t.Fatal("other workspace changed", events, err)
	}
	if err = identities.Accept(ctx, other, invite); err != nil {
		t.Fatal("invitation lost", err)
	}
	var saved string
	identities.db.QueryRow(`SELECT token FROM portal_collectors WHERE workspace=?`, ws).Scan(&saved)
	if saved != hash(key) {
		t.Fatal("collector credential changed")
	}
}
