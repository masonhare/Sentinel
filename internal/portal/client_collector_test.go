package portal

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalLegacyHandoffPreservesPairingAndRejectsRemoteOrWrongSource(t *testing.T) {
	s := openTest(t)
	u := registerTest(t, s, "legacy@example.test")
	ws := own(t, s, u)
	key, err := s.Pair(context.Background(), ws)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`UPDATE portal_collectors SET source='saved-source' WHERE workspace=?`, ws); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = os.WriteFile(filepath.Join(dir, "collector-key.txt"), []byte(key), 0600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "collector.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`CREATE TABLE portal_sender_state(id INTEGER PRIMARY KEY,payload TEXT); INSERT INTO portal_sender_state VALUES(1,'{"Source":"saved-source"}')`); err != nil {
		t.Fatal(err)
	}
	h := New(s, nil, http.NotFoundHandler())
	h.LegacyCollectorDirectory = dir
	b := logged(t, s, u)
	call := func(remote string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "https://server.test/api/portal/client-collector", bytes.NewBufferString(`{"recoverLocal":true}`))
		r.RemoteAddr = remote
		r.TLS = &tls.ConnectionState{}
		r.AddCookie(b.cookie)
		r.Header.Set("Origin", "https://server.test")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Sentinel-CSRF", b.csrf)
		r.Header.Set("X-Sentinel-Workspace", ws)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := call("192.168.4.99:4567"); w.Code != 409 {
		t.Fatal("remote handoff allowed", w.Code)
	}
	w := call("127.0.0.1:4567")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var result map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &result)
	if result["localCollection"] != dir || result["credential"] != "" {
		t.Fatal("invalid handoff response")
	}
	if _, err = db.Exec(`UPDATE portal_sender_state SET payload='{"Source":"different-source"}'`); err != nil {
		t.Fatal(err)
	}
	if w = call("127.0.0.1:4567"); w.Code != 409 {
		t.Fatal("wrong source accepted", w.Code)
	}
	var token, source string
	if err = s.db.QueryRow(`SELECT token,source FROM portal_collectors WHERE workspace=?`, ws).Scan(&token, &source); err != nil || token != hash(key) || source != "saved-source" {
		t.Fatal("handoff changed pairing", err)
	}
}

func TestDesktopClientConnectsRemotelyOnlyToOwnWorkspace(t *testing.T) {
	s := openTest(t)
	owner := registerTest(t, s, "owner@example.test")
	other := registerTest(t, s, "other@example.test")
	h := New(s, nil, http.NotFoundHandler())
	ws := own(t, s, owner)
	otherWS := own(t, s, other)
	call := func(b browser, workspace, credential string, csrf, secure bool, existingOnly ...bool) *httptest.ResponseRecorder {
		payload := map[string]any{"credential": credential}
		if len(existingOnly) > 0 {
			payload["existingOnly"] = existingOnly[0]
		}
		raw, _ := json.Marshal(payload)
		r := httptest.NewRequest("POST", "https://server.test/api/portal/client-collector", bytes.NewReader(raw))
		r.RemoteAddr = "192.168.4.99:4567"
		if secure {
			r.TLS = &tls.ConnectionState{}
		}
		r.Header.Set("Origin", "https://server.test")
		if !secure {
			r.Header.Set("Origin", "http://server.test")
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Sentinel-Workspace", workspace)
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
	b := logged(t, s, owner)
	// Import validation must not pair an empty workspace as a side effect.
	check := call(b, ws, "invalid-old-source", true, true, true)
	if check.Code != 409 {
		t.Fatal("missing source import accepted", check.Code)
	}
	var paired int
	if err := s.db.QueryRow(`SELECT count(*) FROM portal_collectors`).Scan(&paired); err != nil || paired != 0 {
		t.Fatal("import validation created a collector", err)
	}
	for _, tc := range []struct {
		b            browser
		ws           string
		csrf, secure bool
		want         int
	}{
		{browser{}, ws, false, true, 401}, {b, ws, false, true, 403}, {b, ws, true, false, 403}, {b, otherWS, true, true, 403},
	} {
		if w := call(tc.b, tc.ws, "", tc.csrf, tc.secure); w.Code != tc.want {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	w := call(b, ws, "", true, true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var result struct{ Workspace, Credential string }
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Workspace != ws || len(result.Credential) < 20 {
		t.Fatal("invalid pairing")
	}
	if w = call(b, ws, "", true, true); w.Code != 409 {
		t.Fatal("second installation stole collector", w.Code)
	}
	if w = call(b, ws, result.Credential, true, true); w.Code != 200 {
		t.Fatal("saved collector did not reconnect", w.Code)
	}
	var again struct{ Credential string }
	_ = json.Unmarshal(w.Body.Bytes(), &again)
	if again.Credential != result.Credential {
		t.Fatal("reconnect rotated credential")
	}
	if w = call(logged(t, s, other), otherWS, "", true, true); w.Code != 200 {
		t.Fatal("another account could not connect its own collector")
	}
	// Membership in another workspace never permits pairing its collector.
	if _, err := s.db.Exec(`INSERT INTO portal_members VALUES(?,?,'investigator')`, ws, other.ID); err != nil {
		t.Fatal(err)
	}
	if w = call(logged(t, s, other), ws, "", true, true); w.Code != 403 {
		t.Fatal("investigator could pair another owner's collector")
	}
}
