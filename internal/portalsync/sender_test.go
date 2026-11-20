package portalsync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/httpapi"
	"project-sentinel/internal/learning"
	"project-sentinel/internal/portal"
	"project-sentinel/internal/store"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type fixture struct {
	sender                      *Sender
	server                      *portal.Server
	identities                  *portal.Store
	workspace, credential, path string
	replica                     *sql.DB
	source                      *store.SQLiteObservationStore
	owner                       portal.User
}

func setup(t testing.TB, n int) *fixture {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	identity, e := portal.Open(filepath.Join(dir, "portal.db"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { identity.Close() })
	u, e := identity.Register(ctx, "Manager", "manager@example.test", "test-password-123456", "", true)
	if e != nil {
		t.Fatal(e)
	}
	workspaces, e := identity.Workspaces(ctx, u)
	if e != nil {
		t.Fatal(e)
	}
	ws := workspaces[0].ID
	key, e := identity.Pair(ctx, ws)
	if e != nil {
		t.Fatal(e)
	}
	sourcePath := filepath.Join(dir, "local.db")
	obs, e := store.OpenSQLiteObservationStore(ctx, sourcePath)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { obs.Close() })
	base, e := store.OpenSQLiteBaselineStore(ctx, sourcePath)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { base.Close() })
	changes, e := store.OpenSQLiteChangeStore(ctx, sourcePath)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { changes.Close() })
	live, e := learning.New(ctx, sourcePath, obs, base)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { live.Close() })
	items := []core.Observation{}
	at := time.Date(2026, 11, 19, 12, 0, 0, 123456789, time.UTC)
	for i := 0; i < n; i++ {
		items = append(items, core.Observation{DeviceID: "10.77.0.10", Destination: "example.test", Protocol: "https", Bytes: int64(i + 1), Connections: 1, ObservedAt: at.Add(time.Duration(i) * time.Nanosecond)})
	}
	if e = obs.SaveObservations(ctx, items); e != nil {
		t.Fatal(e)
	}
	replicaPath := filepath.Join(dir, "remote.db")
	remoteObs, e := store.OpenSQLiteObservationStore(ctx, replicaPath)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { remoteObs.Close() })
	remoteBase, e := store.OpenSQLiteBaselineStore(ctx, replicaPath)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { remoteBase.Close() })
	remoteChanges, e := store.OpenSQLiteChangeStore(ctx, replicaPath)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { remoteChanges.Close() })
	remoteLive, e := learning.New(ctx, replicaPath, remoteObs, remoteBase)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { remoteLive.Close() })
	replica, e := sql.Open("sqlite", replicaPath)
	if e != nil {
		t.Fatal(e)
	}
	replica.SetMaxOpenConns(1)
	replica.Exec(`PRAGMA busy_timeout=10000`)
	t.Cleanup(func() { replica.Close() })
	api, e := httpapi.New(8080, 30*time.Second, nil)
	if e != nil {
		t.Fatal(e)
	}
	api.RegisterChanges(portal.Reader{Source: remoteChanges, Store: identity, Workspace: ws})
	p := portal.New(identity, "setup", func(id string) (portal.Backend, error) {
		if id != ws {
			return portal.Backend{}, errors.New("wrong workspace")
		}
		return portal.Backend{Handler: api.Handler(), Changes: remoteChanges, Replica: replica, Reload: remoteLive.ReloadStoredState}, nil
	}, http.NotFoundHandler())
	t.Cleanup(func() { p.Close() })
	s, e := Open(sourcePath, "http://127.0.0.1:8083", key)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	s.Snapshot = func(context.Context) (portal.SyncBatch, error) {
		return portal.SyncBatch{CaptureHealthy: true, Demo: true, Reset: "generation-1", Learning: json.RawMessage(`{"enabled":true,"captureHealthy":true}`)}, nil
	}
	s.Execute = func(context.Context, portal.Control) portal.ControlResult {
		return portal.ControlResult{Code: 200, Body: json.RawMessage(`{"phase":"learning"}`)}
	}
	s.Client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, r)
		return rec.Result(), nil
	})}
	return &fixture{s, p, identity, ws, key, sourcePath, replica, obs, u}
}

func BenchmarkIdleMetadataSynchronization(b *testing.B) {
	f := setup(b, 0)
	ctx := context.Background()
	if err := f.sender.Once(ctx); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := f.sender.Once(ctx); err != nil {
			b.Fatal(err)
		}
	}
}
func TestLostAcknowledgementRestartAndNanosecondPrecision(t *testing.T) {
	f := setup(t, 95)
	ctx := context.Background()
	normal := f.sender.Client
	f.sender.Client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		response, e := normal.Do(r)
		if response != nil {
			io.Copy(io.Discard, response.Body)
			response.Body.Close()
		}
		if e != nil {
			return nil, e
		}
		return nil, errors.New("lost response after commit")
	})}
	if f.sender.Once(ctx) == nil {
		t.Fatal("lost acknowledgement not reported")
	}
	var n int
	f.replica.QueryRow(`SELECT count(*) FROM observations`).Scan(&n)
	if n != 40 {
		t.Fatalf("first bounded batch: %d", n)
	}
	f.sender.Close()
	restarted, e := Open(f.path, "http://127.0.0.1:8083", f.credential)
	if e != nil {
		t.Fatal(e)
	}
	defer restarted.Close()
	restarted.Client = normal
	restarted.Snapshot = f.sender.Snapshot
	restarted.Execute = f.sender.Execute
	for i := 0; i < 5; i++ {
		if e = restarted.Once(ctx); e != nil {
			t.Fatal(e)
		}
	}
	f.replica.QueryRow(`SELECT count(*) FROM observations`).Scan(&n)
	if n != 95 {
		t.Fatalf("retry/restart duplicated or lost observations: %d", n)
	}
	var first int64
	f.replica.QueryRow(`SELECT min(observed_at_unix_nano) FROM observations`).Scan(&first)
	want := time.Date(2026, 11, 19, 12, 0, 0, 123456789, time.UTC).UnixNano()
	if first != want {
		t.Fatalf("timestamp lost precision: %d != %d", first, want)
	}
	state, e := f.identities.Collector(ctx, f.workspace)
	if e != nil || !state.InitialComplete || state.Backlog != 0 || !state.Connected || !state.Demo {
		t.Fatalf("status %+v %v", state, e)
	}
	if e = f.identities.RevokeCollector(ctx, f.workspace); e != nil {
		t.Fatal(e)
	}
	if restarted.Once(ctx) == nil {
		t.Fatal("revoked collector still submitted data")
	}
	f.replica.QueryRow(`SELECT count(*) FROM observations`).Scan(&n)
	if n != 95 {
		t.Fatal("revocation removed history")
	}
}
func TestResetFailsClosedAndCentralCommentsSurviveSynchronization(t *testing.T) {
	f := setup(t, 2)
	ctx := context.Background()
	if e := f.sender.Once(ctx); e != nil {
		t.Fatal(e)
	}
	if e := f.identities.Append(ctx, f.workspace, "finding", f.owner, "Saved investigation", "explained"); e != nil {
		t.Fatal(e)
	}
	if e := f.sender.Once(ctx); e != nil {
		t.Fatal(e)
	}
	events, e := f.identities.Events(ctx, f.workspace, "finding")
	if e != nil || len(events) != 1 {
		t.Fatal("central comments changed", e)
	}
	f.sender.Snapshot = func(context.Context) (portal.SyncBatch, error) { return portal.SyncBatch{Reset: "generation-2"}, nil }
	if e = f.sender.Once(ctx); e == nil || !strings.Contains(e.Error(), "reset") {
		t.Fatal("changed generation did not stop", e)
	}
	var n int
	f.replica.QueryRow(`SELECT count(*) FROM observations`).Scan(&n)
	if n != 2 {
		t.Fatal("reset changed replica")
	}
}
func TestOwnerCommandAcknowledgedAndInvestigatorRejected(t *testing.T) {
	f := setup(t, 1)
	ctx := context.Background()
	if e := f.sender.Once(ctx); e != nil {
		t.Fatal(e)
	}
	token, csrf, e := f.identities.Session(ctx, f.owner)
	if e != nil {
		t.Fatal(e)
	}
	var executions atomic.Int32
	f.sender.Execute = func(_ context.Context, c portal.Control) portal.ControlResult {
		executions.Add(1)
		return portal.ControlResult{Code: 200, Body: json.RawMessage(`{"phase":"learning"}`)}
	}
	response := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		r := httptest.NewRequest("POST", "http://portal.test/api/live/learning/start", strings.NewReader(`{"mode":"demo"}`))
		r.Header.Set("Origin", "http://portal.test")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Sentinel-CSRF", csrf)
		r.Header.Set("X-Sentinel-Workspace", f.workspace)
		r.AddCookie(&http.Cookie{Name: "sentinel_portal_session", Value: token})
		w := httptest.NewRecorder()
		f.server.ServeHTTP(w, r)
		response <- w
	}()
	for i := 0; i < 30; i++ {
		if e = f.sender.Once(ctx); e != nil {
			t.Fatal(e)
		}
		select {
		case w := <-response:
			if w.Code != 200 || !strings.Contains(w.Body.String(), "learning") {
				t.Fatal(w.Code, w.Body.String())
			}
			if executions.Load() != 1 {
				t.Fatal("command repeated")
			}
			return
		case <-time.After(5 * time.Millisecond):
		}
	}
	t.Fatal("command did not receive acknowledgement")
}
func TestTransportRequiresTLSBeyondLoopback(t *testing.T) {
	for _, u := range []string{"http://192.168.4.26:8083", "https://user:secret@example.test", "https://example.test?key=x"} {
		if _, e := Open(filepath.Join(t.TempDir(), "x.db"), u, "key"); e == nil {
			t.Fatal(fmt.Sprintf("unsafe endpoint accepted: %s", u))
		}
	}
}

func TestSourceModeCannotMixSimulationAndRealCapture(t *testing.T) {
	f := setup(t, 1)
	ctx := context.Background()
	if err := f.sender.Once(ctx); err != nil {
		t.Fatal(err)
	}
	f.sender.Snapshot = func(context.Context) (portal.SyncBatch, error) {
		return portal.SyncBatch{Reset: "generation-1", Demo: false}, nil
	}
	if err := f.sender.Once(ctx); err == nil || !strings.Contains(err.Error(), "source mode") {
		t.Fatal("mixed source mode accepted", err)
	}
}

func TestCommandFromOldGenerationNeverExecutes(t *testing.T) {
	f := setup(t, 0)
	ctx := context.Background()
	var calls atomic.Int32
	f.sender.Execute = func(context.Context, portal.Control) portal.ControlResult {
		calls.Add(1)
		return portal.ControlResult{Code: 200, Body: json.RawMessage(`{}`)}
	}
	if err := f.sender.execute(ctx, portal.Control{ID: "old-generation", Reset: "old", Action: "approve", Expires: time.Now().Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 0 {
		t.Fatal("stale approval executed")
	}
	var saved string
	if err := f.sender.db.QueryRow(`SELECT result FROM portal_sender_commands WHERE id='old-generation'`).Scan(&saved); err != nil || !strings.Contains(saved, "generation changed") {
		t.Fatal(saved, err)
	}
}

func TestInvestigatorCannotPairCollectorOrControlLearning(t *testing.T) {
	f := setup(t, 1)
	ctx := context.Background()
	if err := f.sender.Once(ctx); err != nil {
		t.Fatal(err)
	}
	user, err := f.identities.Register(ctx, "Technician", "tech@example.test", "test-password-123456", "", true)
	if err != nil {
		t.Fatal(err)
	}
	invite, err := f.identities.Invite(ctx, f.workspace, user.Email)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.identities.Accept(ctx, user, invite); err != nil {
		t.Fatal(err)
	}
	session, csrf, err := f.identities.Session(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/live/learning/approve", "/api/portal/pair-collector", "/api/portal/revoke-collector", "/api/network/reset"} {
		req := httptest.NewRequest("POST", "http://portal.test"+path, strings.NewReader(`{}`))
		req.Header.Set("Origin", "http://portal.test")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Sentinel-CSRF", csrf)
		req.Header.Set("X-Sentinel-Workspace", f.workspace)
		req.AddCookie(&http.Cookie{Name: "sentinel_portal_session", Value: session})
		rec := httptest.NewRecorder()
		f.server.ServeHTTP(rec, req)
		if rec.Code != 403 {
			t.Fatalf("investigator operation %s returned %d", path, rec.Code)
		}
	}
}

func TestCredentialRotationResumesSameSourceWithoutDuplicatingRows(t *testing.T) {
	f := setup(t, 2)
	ctx := context.Background()
	if err := f.sender.Once(ctx); err != nil {
		t.Fatal(err)
	}
	next, err := f.identities.Pair(ctx, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.sender.Once(ctx); err == nil {
		t.Fatal("previous credential still accepted")
	}
	f.sender.Credential = next
	if err = f.sender.Once(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = f.replica.QueryRow(`SELECT count(*) FROM observations`).Scan(&count); err != nil || count != 2 {
		t.Fatal("rotation duplicated source data", count, err)
	}
}
