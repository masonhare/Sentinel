package portal

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopPairingRequiresLocalOwnerAndCannotRedirect(t *testing.T) {
	s := openTest(t)
	owner := registerTest(t, s, "owner@example.test")
	other := registerTest(t, s, "other@example.test")
	ws := own(t, s, owner)
	h := New(s, "private-operator-key", nil, http.NotFoundHandler())
	h.DesktopMode = "demo"
	h.DesktopCredentialFile = filepath.Join(t.TempDir(), "key.txt")
	b := logged(t, s, owner)
	call := func(browser browser, addr, workspace string, csrf bool) *httptest.ResponseRecorder {
		data := []byte(`{}`)
		r := httptest.NewRequest("POST", "https://sentinel.test/api/portal/desktop-collector", bytes.NewReader(data))
		r.RemoteAddr = addr
		r.TLS = &tls.ConnectionState{}
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("192.168.4.30"), Port: 8443}))
		r.Header.Set("Origin", "https://sentinel.test")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Sentinel-Workspace", workspace)
		if csrf {
			r.Header.Set("X-Sentinel-CSRF", browser.csrf)
		}
		r.AddCookie(browser.cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, tc := range []struct {
		addr string
		csrf bool
	}{
		{"192.168.4.32:1000", true},
		{"127.0.0.1:1000", false},
	} {
		if w := call(b, tc.addr, ws, tc.csrf); w.Code != 403 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if _, err := os.Stat(h.DesktopCredentialFile); !os.IsNotExist(err) {
		t.Fatal("failed requests saved a credential", err)
	}
	if w := call(logged(t, s, other), "127.0.0.1:1000", ws, true); w.Code != 403 {
		t.Fatal(w.Code)
	}
	w := call(b, "192.168.4.30:1000", ws, true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	key, err := os.ReadFile(h.DesktopCredentialFile)
	if err != nil || len(key) < 20 {
		t.Fatal("credential not persisted", err)
	}
	var stored string
	if err = s.db.QueryRow(`SELECT token FROM portal_collectors WHERE workspace=?`, ws).Scan(&stored); err != nil || stored != hash(string(key)) {
		t.Fatal("pairing does not match", err)
	}
	if w = call(b, "127.0.0.1:1000", ws, true); w.Code != 200 {
		t.Fatal("duplicate setup redirected collector", w.Code)
	}
	if w = call(logged(t, s, other), "127.0.0.1:1000", own(t, s, other), true); w.Code != 409 {
		t.Fatal("another local account could redirect the saved connection", w.Code)
	}
	after, _ := os.ReadFile(h.DesktopCredentialFile)
	if !bytes.Equal(key, after) {
		t.Fatal("duplicate setup rotated key")
	}
}

func TestDesktopSetupUsesSocketAddressAndRequiresTLSOnLAN(t *testing.T) {
	for _, tc := range []struct {
		name, remote               string
		secure, localContext, want bool
	}{
		{"loopback", "127.0.0.1:1234", false, false, true},
		{"host LAN HTTPS", "192.168.4.30:1234", true, true, true},
		{"host LAN HTTP", "192.168.4.30:1234", false, true, false},
		{"other LAN device", "192.168.4.32:1234", true, true, false},
		{"missing socket context", "192.168.4.30:1234", true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "http://sentinel.test/", nil)
			r.RemoteAddr = tc.remote
			r.Header.Set("X-Forwarded-For", "127.0.0.1")
			if tc.secure {
				r.TLS = &tls.ConnectionState{}
			}
			if tc.localContext {
				r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("192.168.4.30"), Port: 8443}))
			}
			if got := desktopLocalRequest(r); got != tc.want {
				t.Fatalf("local=%v, want %v", got, tc.want)
			}
		})
	}
}

func TestDesktopInitialConnectionReusesItsOwnerWorkspace(t *testing.T) {
	s := openTest(t)
	u := registerTest(t, s, "owner@example.test")
	ws := own(t, s, u)
	old, err := s.Pair(context.Background(), ws)
	if err != nil {
		t.Fatal(err)
	}
	h := New(s, "setup", nil, http.NotFoundHandler())
	h.DesktopMode = "live"
	h.DesktopCredentialFile = filepath.Join(t.TempDir(), "live-key.txt")
	b := logged(t, s, u)
	raw := bytes.NewBufferString(`{}`)
	r := httptest.NewRequest("POST", "http://sentinel.test/api/portal/desktop-collector", raw)
	r.Header.Set("Content-Type", "application/json")
	r.RemoteAddr = "127.0.0.1:1000"
	r.Header.Set("Origin", "http://sentinel.test")
	r.Header.Set("X-Sentinel-Workspace", ws)
	r.Header.Set("X-Sentinel-CSRF", b.csrf)
	r.AddCookie(b.cookie)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var result struct {
		Workspace string `json:"workspace"`
	}
	json.Unmarshal(w.Body.Bytes(), &result)
	if result.Workspace != ws {
		t.Fatal("desktop launch created another owner workspace")
	}
	var token string
	s.db.QueryRow(`SELECT token FROM portal_collectors WHERE workspace=?`, ws).Scan(&token)
	if token == hash(old) {
		t.Fatal("initial local pairing did not replace its stale credential")
	}
	role, err := s.Role(context.Background(), u.ID, result.Workspace)
	if err != nil || role != "owner" {
		t.Fatal("new workspace not owned", err)
	}
}
