package httpapi

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestResetNeedsLocalExplicitConfirmation(t *testing.T) {
	calls := 0
	s, _ := New(8080, time.Second, []string{"http://localhost:5173"})
	s.RegisterNetworkReset(func(context.Context, time.Time) (time.Time, error) { calls++; return time.Now(), nil }, true)
	for _, tc := range []struct {
		method, remote, origin, host, header, body string
		want                                       int
	}{
		{"GET", "127.0.0.1:5000", "", "localhost:5173", "network", `{"confirmation":"RESET NETWORK"}`, 405},
		{"POST", "192.168.1.5:5000", "", "localhost:5173", "network", `{"confirmation":"RESET NETWORK"}`, 403},
		{"POST", "127.0.0.1:5000", "http://evil.example", "localhost:5173", "network", `{"confirmation":"RESET NETWORK"}`, 403},
		{"POST", "127.0.0.1:5000", "", "evil.example:5173", "network", `{"confirmation":"RESET NETWORK"}`, 403},
		{"POST", "127.0.0.1:5000", "", "localhost:5173", "", `{"confirmation":"RESET NETWORK"}`, 415},
		{"POST", "127.0.0.1:5000", "", "localhost:5173", "network", `{"confirmation":"yes"}`, 400},
		{"POST", "127.0.0.1:5000", "", "localhost:5173", "network", `{"confirmation":"RESET NETWORK","extra":true}`, 400},
		{"POST", "127.0.0.1:5000", "", "localhost:5173", "network", `{"confirmation":"RESET NETWORK"}{}`, 400},
		{"POST", "127.0.0.1:5000", "http://localhost:5173", "localhost:5173", "network", `{"confirmation":"RESET NETWORK"}`, 200},
		// Vite forwards the website Origin while rewriting Host to port 8080.
		{"POST", "127.0.0.1:5000", "http://localhost:5173", "localhost:8080", "network", `{"confirmation":"RESET NETWORK"}`, 200},
	} {
		r := httptest.NewRequest(tc.method, "http://"+tc.host+"/api/network/reset", strings.NewReader(tc.body))
		r.RemoteAddr = tc.remote
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Sentinel-Reset", tc.header)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatal(tc, w.Code, w.Body.String())
		}
	}
	if calls != 2 {
		t.Fatal("reset ran without confirmation", calls)
	}
}

func TestResetOriginTrustIsLimitedToConfiguredLoopbackWebsites(t *testing.T) {
	for _, tc := range []struct {
		origin string
		want   int
	}{
		{"http://127.0.0.1:5173", 200},
		{"http://[::1]:5173", 200},
		{"http://localhost:9999", 403},
		{"https://example.com", 403},
		{"http://localhost.evil.example:5173", 403},
		{"http://localhost:5173/path", 403},
		{"http://localhost:5173?", 403},
		{"http://user@localhost:5173", 403},
		{"null", 403},
	} {
		t.Run(tc.origin, func(t *testing.T) {
			calls := 0
			s, _ := New(8080, time.Second, []string{"http://127.0.0.1:5173", "http://[::1]:5173", "https://example.com", "http://localhost:5173/path"})
			s.RegisterNetworkReset(func(context.Context, time.Time) (time.Time, error) { calls++; return time.Now(), nil }, true)
			r := httptest.NewRequest("POST", "http://localhost:8080/api/network/reset", strings.NewReader(`{"confirmation":"RESET NETWORK"}`))
			r.RemoteAddr = "[::1]:5000"
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-Sentinel-Reset", "network")
			r.Header.Set("X-Forwarded-Host", "localhost:9999")
			w := httptest.NewRecorder()
			// Exercise the reset guard directly as well as the CORS-protected
			// requests above, so an allowed external CORS origin cannot reset.
			s.Router.ServeHTTP(w, r)
			if w.Code != tc.want || (calls == 1) != (tc.want == 200) {
				t.Fatalf("status=%d calls=%d body=%s", w.Code, calls, w.Body.String())
			}
		})
	}
}
func TestResetFailureIsReported(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		s, _ := New(8080, time.Second, nil)
		s.RegisterNetworkReset(func(context.Context, time.Time) (time.Time, error) {
			return time.Time{}, errors.New("private database details")
		}, enabled)
		r := httptest.NewRequest("POST", "http://localhost:8080/api/network/reset", strings.NewReader(`{"confirmation":"RESET NETWORK"}`))
		r.RemoteAddr = "127.0.0.1:5000"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Sentinel-Reset", "network")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		want := 409
		if enabled {
			want = 500
		}
		if w.Code != want || strings.Contains(w.Body.String(), "private database") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}
