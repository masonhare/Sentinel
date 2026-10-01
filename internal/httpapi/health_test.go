package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
	"project-sentinel/internal/httpapi"
)

func TestHealthEndpoint(t *testing.T) {
	for _, tc := range []struct {
		name, service string
		canceled      bool
		status        int
		message       string
	}{
		{"ready", "sentinel", false, 200, "startup checks passed"},
		{"unready", "", false, 503, "service name is required"},
		{"canceled", "sentinel", true, 503, "context canceled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, err := app.New(config.Config{ServiceName: tc.service, Environment: "test"})
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			s, err := httpapi.New(8080, time.Second, []string{"http://localhost:5173"})
			if err != nil {
				t.Fatal(err)
			}
			s.RegisterHealth(a, "test")
			r := httptest.NewRequest("GET", "/api/health", nil)
			ctx, cancel := context.WithCancel(r.Context())
			defer cancel()
			if tc.canceled {
				cancel()
			}
			r = r.WithContext(ctx)
			r.Header.Set("Origin", "http://localhost:5173")
			w := httptest.NewRecorder()
			before := time.Now().UTC()
			if tc.canceled {
				// The outer timeout middleware can respond before a canceled
				// handler runs. Exercise the readiness handler directly here.
				s.Router.ServeHTTP(w, r)
			} else {
				s.Handler().ServeHTTP(w, r)
			}
			if w.Code != tc.status {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			if w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("incorrect headers")
			}
			if !tc.canceled && w.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
				t.Fatal("missing CORS")
			}
			var data map[string]json.RawMessage
			if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
				t.Fatal(err)
			}
			if len(data) != 5 {
				t.Fatalf("unexpected JSON keys: %v", data)
			}
			for key, want := range map[string]string{"service": tc.service, "environment": "test", "message": tc.message} {
				var got string
				if err := json.Unmarshal(data[key], &got); err != nil || got != want {
					t.Fatalf("%s: %s", key, data[key])
				}
			}
			var ready bool
			if err := json.Unmarshal(data["ready"], &ready); err != nil || ready != (tc.status == 200) {
				t.Fatal("incorrect readiness")
			}
			var checked time.Time
			if err := json.Unmarshal(data["checked"], &checked); err != nil || checked.Before(before) || checked.After(time.Now().UTC()) || checked.Location() != time.UTC {
				t.Fatalf("incorrect timestamp: %s", data["checked"])
			}
		})
	}
}

func TestHealthRejectsPOST(t *testing.T) {
	s, _ := httpapi.New(8080, time.Second, nil)
	a, err := app.New(config.Config{ServiceName: "sentinel"})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	s.RegisterHealth(a, "test")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/health", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status %d", w.Code)
	}
}
