package portal

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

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
