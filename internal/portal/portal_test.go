package portal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/httpapi"
	"project-sentinel/internal/store"
)

const testPassword = "not-a-real-password-123"

func TestInvitationUsesLANAddressEvenWhenOwnerUsesLocalhost(t *testing.T) {
	s := openTest(t)
	owner := registerTest(t, s, "manager@example.test")
	ws := own(t, s, owner)
	server := New(s, "key", nil, http.NotFoundHandler())
	server.PublicURL = "https://192.168.4.30:8443"
	rec := request(server, logged(t, s, owner), "POST", "/api/portal/invite", ws, map[string]string{"email": "tech@example.test"}, true)
	var result struct {
		Token string `json:"token"`
		URL   string `json:"invitationURL"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body.String(), err)
	}
	if result.Token == "" || result.URL != "https://192.168.4.30:8443/?invite="+result.Token {
		t.Fatal("invitation points at owner's localhost", result.URL)
	}
}

func openTest(t *testing.T) *Store {
	t.Helper()
	s, e := Open(filepath.Join(t.TempDir(), "portal.db"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
func registerTest(t *testing.T, s *Store, address string) User {
	t.Helper()
	u, e := s.Register(context.Background(), address, address, testPassword, "", true)
	if e != nil {
		t.Fatal(e)
	}
	return u
}
func own(t *testing.T, s *Store, u User) string {
	t.Helper()
	w, e := s.Workspaces(context.Background(), u)
	if e != nil || len(w) == 0 {
		t.Fatalf("workspaces: %v %v", w, e)
	}
	return w[0].ID
}
func TestInvitationIdentityExpiryRevocationAndRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "portal.db")
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { s.Close() }()
	manager := registerTest(t, s, "manager@example.test")
	clinic := own(t, s, manager)
	token, e := s.Invite(ctx, clinic, "tech@example.test")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Register(ctx, "Wrong", "other@example.test", testPassword, token, false); e == nil {
		t.Fatal("forwarded invitation created another identity")
	}
	tech, e := s.Register(ctx, "Technician", "tech@example.test", testPassword, token, false)
	if e != nil {
		t.Fatal(e)
	}
	w, e := s.Workspaces(ctx, tech)
	if e != nil || len(w) != 2 || w[0].Role != "owner" || w[0].ID == clinic || w[1].ID != clinic {
		t.Fatalf("default plus invited workspace: %+v %v", w, e)
	}
	if e = s.Accept(ctx, tech, token); e == nil {
		t.Fatal("invitation reused")
	}
	token, e = s.Invite(ctx, clinic, "tech@example.test")
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	s.now = func() time.Time { return now.Add(49 * time.Hour) }
	if s.Accept(ctx, tech, token) == nil {
		t.Fatal("expired invitation accepted")
	}
	s.now = time.Now
	session, _, e := s.Session(ctx, tech)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(path)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.Authenticate(ctx, session); e != nil {
		t.Fatal("session not durable", e)
	}
	if e = s.Revoke(ctx, clinic, tech.Email); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Role(ctx, tech.ID, clinic); e == nil {
		t.Fatal("revocation failed")
	}
	if _, e = s.Role(ctx, tech.ID, w[0].ID); e != nil {
		t.Fatal("revocation damaged own workspace")
	}
	if s.Accept(ctx, tech, token) == nil {
		t.Fatal("revoked pending invitation accepted")
	}
	if e = s.Recover(ctx, tech.Email, "replacement-password-1234"); e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.Authenticate(ctx, session); e == nil {
		t.Fatal("recovery retained old session")
	}
	if _, e = s.Login(ctx, tech.Email, testPassword); e == nil {
		t.Fatal("old password still valid")
	}
	if _, e = s.Login(ctx, tech.Email, "replacement-password-1234"); e != nil {
		t.Fatal(e)
	}
	if e = s.Disable(ctx, tech.Email); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Login(ctx, tech.Email, "replacement-password-1234"); e == nil {
		t.Fatal("disabled account signed in")
	}
}
func TestSessionsExpireAndAttemptsAreBounded(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	u := registerTest(t, s, "a@example.test")
	token, _, e := s.Session(ctx, u)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	s.now = func() time.Time { return now.Add(13 * time.Hour) }
	if _, _, e = s.Authenticate(ctx, token); e == nil {
		t.Fatal("expired session accepted")
	}
	for i := 0; i < 15; i++ {
		if !s.Attempt(ctx, "client") {
			t.Fatal("limited prematurely")
		}
	}
	if s.Attempt(ctx, "client") {
		t.Fatal("limit not enforced")
	}
	s.now = func() time.Time { return now.Add(14 * time.Hour) }
	if !s.Attempt(ctx, "client") {
		t.Fatal("limit did not expire")
	}
}
func finding(t *testing.T) *store.ChangeMemoryStore {
	t.Helper()
	m := store.NewChangeMemoryStore()
	now := time.Now().UTC()
	c, e := core.NewBehavioralChange("same-id", "10.0.0.1", "Original detector finding", core.RiskLow, []core.Observation{{DeviceID: "10.0.0.1", Destination: "service.test", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: now}}, now)
	if e != nil {
		t.Fatal(e)
	}
	c.Notes = "Legacy note"
	c.ReviewedBy = "Unverified"
	if e = m.Save(context.Background(), c); e != nil {
		t.Fatal(e)
	}
	return m
}

type browser struct {
	cookie *http.Cookie
	csrf   string
}

func logged(t *testing.T, s *Store, u User) browser {
	t.Helper()
	token, csrf, e := s.Session(context.Background(), u)
	if e != nil {
		t.Fatal(e)
	}
	return browser{&http.Cookie{Name: cookieName, Value: token}, csrf}
}
func request(h http.Handler, b browser, method, path, ws string, data any, csrf bool) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if data != nil {
		json.NewEncoder(&buf).Encode(data)
	}
	r := httptest.NewRequest(method, "http://sentinel.test"+path, &buf)
	r.Header.Set("Origin", "http://sentinel.test")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Sentinel-Workspace", ws)
	if b.cookie != nil {
		r.AddCookie(b.cookie)
	}
	if csrf {
		r.Header.Set("X-Sentinel-CSRF", b.csrf)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func TestHTTPIsolationCSRFAndAttributedConcurrentHistory(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	manager := registerTest(t, s, "manager@example.test")
	tech := registerTest(t, s, "tech@example.test")
	outsider := registerTest(t, s, "outsider@example.test")
	clinic := own(t, s, manager)
	techWS := own(t, s, tech)
	token, e := s.Invite(ctx, clinic, tech.Email)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Accept(ctx, tech, token); e != nil {
		t.Fatal(e)
	}
	mb, tb, ob := logged(t, s, manager), logged(t, s, tech), logged(t, s, outsider)
	created := 0
	var mu sync.Mutex
	h := New(s, "operator-key", func(ws string) (Backend, error) {
		mu.Lock()
		created++
		mu.Unlock()
		m := finding(t)
		reader := Reader{Source: m, Store: s, Workspace: ws}
		api, e := httpapi.New(8080, 5*time.Second, nil)
		if e != nil {
			return Backend{}, e
		}
		api.RegisterChanges(reader)
		return Backend{Handler: api.Handler(), Changes: m}, nil
	}, http.NotFoundHandler())
	for _, path := range []string{"/api/devices", "/api/changes/same-id", "/api/reports/summary", "/api/runtime", "/api/health/diagnostics"} {
		if w := request(h, browser{}, "GET", path, clinic, nil, false); w.Code != 401 {
			t.Fatal(path, w.Code)
		}
		if w := request(h, ob, "GET", path, clinic, nil, false); w.Code != 403 {
			t.Fatal("cross-workspace read", path, w.Code)
		}
	}
	if created != 0 {
		t.Fatal("unauthorized request instantiated network data")
	}
	if w := request(h, tb, "POST", "/api/portal/invite", clinic, map[string]string{"email": outsider.Email}, true); w.Code != 403 {
		t.Fatal("investigator invited a member")
	}
	if w := request(h, tb, "POST", "/api/live/learning/start", clinic, map[string]string{}, true); w.Code != 403 {
		t.Fatal("investigator started learning")
	}
	if w := request(h, mb, "POST", "/api/changes/same-id/history", clinic, map[string]string{"comment": "bad csrf"}, false); w.Code != 403 {
		t.Fatal("missing CSRF accepted")
	}
	if w := request(h, mb, "POST", "/api/changes/same-id/history", clinic, map[string]string{"comment": "spoof", "author": "IT"}, true); w.Code != 400 {
		t.Fatal("author spoof accepted")
	}
	var group sync.WaitGroup
	for i := 0; i < 8; i++ {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			b := mb
			if i%2 == 1 {
				b = tb
			}
			w := request(h, b, "POST", "/api/changes/same-id/history", clinic, map[string]string{"comment": fmt.Sprintf("comment %d", i)}, true)
			if w.Code != 201 {
				t.Errorf("append: %d %s", w.Code, w.Body.String())
			}
		}(i)
	}
	group.Wait()
	w := request(h, tb, "PATCH", "/api/changes/same-id", clinic, map[string]string{"status": "explained"}, true)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"explained"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	w = request(h, mb, "GET", "/api/changes/same-id/history", clinic, nil, false)
	var events []Event
	if e = json.Unmarshal(w.Body.Bytes(), &events); e != nil || len(events) != 9 {
		t.Fatalf("events %d %v", len(events), e)
	}
	for _, event := range events {
		if event.AuthorID != manager.ID && event.AuthorID != tech.ID {
			t.Fatal("unauthenticated author")
		}
		if event.At == "" {
			t.Fatal("missing server timestamp")
		}
	}
	w = request(h, tb, "GET", "/api/changes/same-id", techWS, nil, false)
	if strings.Contains(w.Body.String(), `"status":"explained"`) {
		t.Fatal("review status crossed workspace IDs")
	}
	w = request(h, tb, "GET", "/api/changes/same-id/history", techWS, nil, false)
	if w.Body.String() != "[]\n" {
		t.Fatal("history crossed workspace", w.Body.String())
	}
	if e = s.Revoke(ctx, clinic, tech.Email); e != nil {
		t.Fatal(e)
	}
	if w = request(h, tb, "GET", "/api/changes/same-id/history", clinic, nil, false); w.Code != 403 {
		t.Fatal("revoked session still accessed clinic")
	}
}
func TestRegistrationDoesNotExposeDataAndLoginCookie(t *testing.T) {
	s := openTest(t)
	h := New(s, "operator-key", func(string) (Backend, error) {
		t.Fatal("authentication started collection/data backend")
		return Backend{}, nil
	}, http.NotFoundHandler())
	w := request(h, browser{}, "POST", "/api/portal/register", "", map[string]string{"name": "Manager", "email": "manager@example.test", "password": testPassword, "registrationKey": "operator-key"}, false)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("unsafe session cookie")
	}
	if strings.Contains(w.Body.String(), testPassword) || strings.Contains(w.Body.String(), cookies[0].Value) {
		t.Fatal("password or session secret disclosed")
	}
	var a struct {
		User User   `json:"user"`
		CSRF string `json:"csrf"`
	}
	json.Unmarshal(w.Body.Bytes(), &a)
	b := browser{cookies[0], a.CSRF}
	w = request(h, b, "GET", "/api/portal/workspaces", "", nil, false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "My network") || !strings.Contains(w.Body.String(), "No collector configured") {
		t.Fatal(w.Code, w.Body.String())
	}
	w = request(h, b, "POST", "/api/portal/logout", "", map[string]string{}, true)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w = request(h, b, "GET", "/api/portal/me", "", nil, false); w.Code != 401 {
		t.Fatal("logout did not revoke session")
	}
	r := httptest.NewRequest("POST", "http://sentinel.test/api/portal/login", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("login CSRF accepted")
	}
}
func TestExplicitSnapshotImportPreservesSourceAndRefusesOverwrite(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	u := registerTest(t, s, "manager@example.test")
	ws := own(t, s, u)
	dir := t.TempDir()
	source := filepath.Join(t.TempDir(), "source.db")
	obs, e := store.OpenSQLiteObservationStore(ctx, source)
	if e != nil {
		t.Fatal(e)
	}
	defer obs.Close()
	if e = obs.SaveObservations(ctx, []core.Observation{{DeviceID: "10.1.1.1", Destination: "example.test", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: time.Now().UTC()}}); e != nil {
		t.Fatal(e)
	}
	if e = s.ImportSnapshot(ctx, source, dir, ws, "wrong@example.test"); e == nil {
		t.Fatal("wrong owner imported data")
	}
	if e = s.ImportSnapshot(ctx, source, dir, ws, u.Email); e != nil {
		t.Fatal(e)
	}
	obs.Close()
	if _, e = os.Stat(source); e != nil {
		t.Fatal("source removed")
	}
	if e = s.ImportSnapshot(ctx, source, dir, ws, u.Email); e == nil {
		t.Fatal("nonempty workspace overwritten")
	}
}
