package portalsync

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/learning"
	"project-sentinel/internal/portal"
	"project-sentinel/internal/store"
)

func TestOwnerResetClearsBothCopiesAndRejectsOldReplay(t *testing.T) {
	f := setup(t, 3)
	ctx := context.Background()
	base, err := store.OpenSQLiteBaselineStore(ctx, f.path)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	changes, err := store.OpenSQLiteChangeStore(ctx, f.path)
	if err != nil {
		t.Fatal(err)
	}
	defer changes.Close()
	live, err := learning.New(ctx, f.path, f.source, base)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	f.sender.Snapshot = func(context.Context) (portal.SyncBatch, error) {
		return portal.SyncBatch{Demo: true, Reset: live.ResetAfter().UTC().Format(time.RFC3339Nano), Learning: json.RawMessage(`{}`)}, nil
	}
	if err = f.sender.Once(ctx); err != nil {
		t.Fatal(err)
	}
	old, err := f.sender.prepare(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.sender.Once(ctx); err != nil {
		t.Fatal(err)
	}
	if err = f.identities.Append(ctx, f.workspace, "old-finding", f.owner, "review to erase", ""); err != nil {
		t.Fatal(err)
	}
	session, csrf, err := f.identities.Session(ctx, f.owner)
	if err != nil {
		t.Fatal(err)
	}
	request := func(confirmation string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://portal.test/api/network/reset", strings.NewReader(`{"confirmation":"`+confirmation+`"}`))
		r.Header.Set("Origin", "http://portal.test")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Sentinel-Reset", "network")
		r.Header.Set("X-Sentinel-CSRF", csrf)
		r.Header.Set("X-Sentinel-Workspace", f.workspace)
		r.AddCookie(&http.Cookie{Name: "sentinel_portal_session", Value: session})
		w := httptest.NewRecorder()
		f.server.ServeHTTP(w, r)
		return w
	}
	if w := request("wrong"); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	f.sender.Execute = func(c context.Context, command portal.Control) portal.ControlResult {
		if command.Action != "network-reset" {
			t.Fatalf("unexpected action %s", command.Action)
		}
		cutoff := time.Now().UTC().Truncate(time.Second).Add(time.Second)
		if err := live.ResetNetwork(c, changes, cutoff); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(map[string]any{"resetAt": cutoff})
		return portal.ControlResult{Code: 200, Body: raw}
	}
	response := make(chan *httptest.ResponseRecorder, 1)
	go func() { response <- request("RESET NETWORK") }()
	done := false
	for i := 0; i < 80; i++ {
		if err = f.sender.Once(ctx); err != nil {
			t.Fatal(err)
		}
		select {
		case w := <-response:
			if w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			done = true
		case <-time.After(5 * time.Millisecond):
		}
		if done {
			break
		}
	}
	if !done {
		t.Fatal("reset was not acknowledged")
	}
	for _, db := range []struct {
		name  string
		count func() int
	}{
		{"source", func() int { var n int; f.sender.db.QueryRow(`SELECT count(*) FROM observations`).Scan(&n); return n }},
		{"replica", func() int { var n int; f.replica.QueryRow(`SELECT count(*) FROM observations`).Scan(&n); return n }},
	} {
		if n := db.count(); n != 0 {
			t.Fatalf("%s retained %d observations", db.name, n)
		}
	}
	events, err := f.identities.Events(ctx, f.workspace, "old-finding")
	if err != nil || len(events) != 0 {
		t.Fatal("review survived", events, err)
	}
	raw, _ := json.Marshal(old.Batch)
	r := httptest.NewRequest("POST", "http://portal.test/api/collector/sync", bytes.NewReader(raw))
	r.Header.Set("Authorization", "Bearer "+f.credential)
	w := httptest.NewRecorder()
	f.server.ServeHTTP(w, r)
	if w.Code != 409 {
		t.Fatal("old generation replay accepted", w.Code)
	}
	if err = f.source.SaveObservations(ctx, []core.Observation{{DeviceID: "new-device", Destination: "new.test", Protocol: "https", ObservedAt: live.ResetAfter().Add(time.Second), Bytes: 42, Connections: 1}}); err != nil {
		t.Fatal(err)
	}
	if err = f.sender.Once(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = f.replica.QueryRow(`SELECT count(*) FROM observations`).Scan(&n); err != nil || n != 1 {
		t.Fatal("fresh traffic did not resume", n, err)
	}
	if _, err = f.identities.Workspaces(ctx, f.owner); err != nil {
		t.Fatal("account lost", err)
	}
}

func TestResetRecoveryDiscardsOldOutboxAfterSourceCommitted(t *testing.T) {
	f := setup(t, 2)
	ctx := context.Background()
	if err := f.sender.Once(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.sender.prepare(ctx); err != nil {
		t.Fatal(err)
	}
	// Simulate a crash after the source cutoff commits but before sender state did.
	if _, err := f.sender.db.Exec(`INSERT INTO portal_sender_reset VALUES('reset-crash','generation-1')`); err != nil {
		t.Fatal(err)
	}
	f.sender.Snapshot = func(context.Context) (portal.SyncBatch, error) {
		return portal.SyncBatch{Reset: "2026-11-20T12:00:00Z", Demo: true}, nil
	}
	if err := f.sender.recoverNetworkReset(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	f.sender.db.QueryRow(`SELECT count(*) FROM portal_sender_outbox`).Scan(&n)
	if n != 0 {
		t.Fatal("pre-reset outbox survived")
	}
	var raw string
	f.sender.db.QueryRow(`SELECT payload FROM portal_sender_state`).Scan(&raw)
	var state position
	json.Unmarshal([]byte(raw), &state)
	if state.Reset != "2026-11-20T12:00:00Z" || state.Sequence != 0 || len(state.Cursors) != 0 {
		t.Fatal("sender recovery incomplete", raw)
	}
	f.sender.db.QueryRow(`SELECT result FROM portal_sender_commands WHERE id='reset-crash'`).Scan(&raw)
	var result portal.ControlResult
	json.Unmarshal([]byte(raw), &result)
	if result.Code != 200 {
		t.Fatal("reset acknowledgement lost", raw)
	}
}

func TestDesktopModeChangesUseOneSourceAndOneOwnerWorkspace(t *testing.T) {
	f := setup(t, 2)
	ctx := context.Background()
	mode := true
	generation := "generation-1"
	f.sender.Snapshot = func(context.Context) (portal.SyncBatch, error) {
		return portal.SyncBatch{Demo: mode, Reset: generation}, nil
	}
	if err := f.sender.Once(ctx); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(t.TempDir(), "machine-key.txt")
	if err := os.WriteFile(keyPath, []byte(f.credential), 0600); err != nil {
		t.Fatal(err)
	}
	f.server.DesktopCredentialFile = keyPath
	step := 0
	f.sender.Execute = func(ctx context.Context, c portal.Control) portal.ControlResult {
		if c.Action != "network-reset" {
			t.Fatalf("unexpected command %s", c.Action)
		}
		if _, err := f.sender.db.ExecContext(ctx, `DELETE FROM observations`); err != nil {
			t.Fatal(err)
		}
		step++
		generation = time.Date(2026, 11, 20, 12, 0, step, 0, time.UTC).Format(time.RFC3339Nano)
		raw, _ := json.Marshal(map[string]string{"resetAt": generation})
		return portal.ControlResult{Code: 200, Body: raw}
	}
	for _, next := range []bool{false, true} {
		mode = next
		f.server.DesktopMode = "live"
		if mode {
			f.server.DesktopMode = "demo"
		}
		if err := f.sender.PrepareDesktopMode(ctx); err != nil {
			t.Fatal(err)
		}
		if err := f.sender.Once(ctx); err != nil {
			t.Fatal("same-workspace mode transition rejected", err)
		}
		list, err := f.identities.Workspaces(ctx, f.owner)
		if err != nil || len(list) != 1 || list[0].ID != f.workspace {
			t.Fatal("mode change created another workspace", list, err)
		}
		var n int
		f.replica.QueryRow(`SELECT count(*) FROM observations`).Scan(&n)
		if n != 0 {
			t.Fatal("old mode history mixed into active collection")
		}
	}
}
