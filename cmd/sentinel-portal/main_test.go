package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConnectivityProbeNeverServesPortalRoutes(t *testing.T) {
	for _, path := range []string{"/", "/api/portal", "/api/portal/login", "/api/devices", "/server.key", "/api/changes"} {
		r := httptest.NewRecorder()
		connectivityProbe().ServeHTTP(r, httptest.NewRequest("GET", path, nil))
		if r.Code != 404 {
			t.Fatalf("probe exposed %s: %d", path, r.Code)
		}
	}
	rec := httptest.NewRecorder()
	connectivityProbe().ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Sentinel LAN reachable") {
		t.Fatal(rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Set-Cookie") != "" {
		t.Fatal("probe must not set authentication cookies")
	}
	rec = httptest.NewRecorder()
	connectivityProbe().ServeHTTP(rec, httptest.NewRequest("POST", "/healthz", strings.NewReader("private")))
	if rec.Code != 404 {
		t.Fatal("probe accepted a write")
	}
}
