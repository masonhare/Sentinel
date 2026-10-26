package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func TestAuth_Disabled(t *testing.T) {
	cfg := AuthConfig{
		Enabled:     false,
		Token:       "secret-token",
		RequireRead: false,
	}

	handler := AuthMiddleware(cfg)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))

	endpoints := []struct {
		method string
		path   string
	}{
		{"PATCH", "/api/changes/ch-1"},
		{"POST", "/api/baselines/approve"},
		{"POST", "/api/discovery/sweep"},
		{"DELETE", "/api/devices/dev-1/labels"},
		{"GET", "/api/overview"},
		{"GET", "/api/devices"},
		{"GET", "/api/changes"},
		{"GET", "/api/reports/summary"},
		{"GET", "/api/health"},
	}

	for _, ep := range endpoints {
		t.Run(ep.method+" "+ep.path, func(t *testing.T) {
			req := httptest.NewRequest(ep.method, ep.path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 OK for disabled auth, got %d", rec.Code)
			}
		})
	}
}

func TestAuth_MutatingRequiresToken(t *testing.T) {
	cfg := AuthConfig{
		Enabled:     true,
		Token:       "super-secret-token",
		RequireRead: false,
	}

	handler := AuthMiddleware(cfg)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"passed"}`))
	}))

	mutatingEndpoints := []struct {
		method string
		path   string
	}{
		{"PATCH", "/api/changes/ch-42"},
		{"POST", "/api/baselines/approve"},
		{"POST", "/api/discovery/sweep"},
		{"DELETE", "/api/devices/dev-1/labels"},
		{"PUT", "/api/settings"},
	}

	for _, ep := range mutatingEndpoints {
		t.Run(ep.method+" "+ep.path+" missing token", func(t *testing.T) {
			req := httptest.NewRequest(ep.method, ep.path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401 Unauthorized, got %d", rec.Code)
			}
			if rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Errorf("expected WWW-Authenticate: Bearer, got %q", rec.Header().Get("WWW-Authenticate"))
			}
			var body map[string]string
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("invalid json error body: %v", err)
			}
			if !strings.Contains(body["error"], "unauthorized") && !strings.Contains(body["error"], "missing") {
				t.Errorf("expected error message to mention unauthorized/missing, got %q", body["error"])
			}
		})

		t.Run(ep.method+" "+ep.path+" invalid schemes", func(t *testing.T) {
			schemes := []string{
				"Basic dXNlcjpwYXNz",
				"Token super-secret-token",
				"Bearer",
				"Bearer    ",
				"CustomScheme abc",
			}
			for _, authVal := range schemes {
				req := httptest.NewRequest(ep.method, ep.path, nil)
				req.Header.Set("Authorization", authVal)
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)

				if rec.Code != http.StatusUnauthorized {
					t.Fatalf("header %q: expected 401 Unauthorized, got %d", authVal, rec.Code)
				}
				if rec.Header().Get("WWW-Authenticate") != "Bearer" {
					t.Errorf("header %q: expected WWW-Authenticate: Bearer, got %q", authVal, rec.Header().Get("WWW-Authenticate"))
				}
				var body map[string]string
				if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
					t.Fatalf("invalid json response: %v", err)
				}
				if !strings.Contains(body["error"], "scheme") && !strings.Contains(body["error"], "Bearer") {
					t.Errorf("expected error to explain invalid scheme, got: %q", body["error"])
				}
			}
		})

		t.Run(ep.method+" "+ep.path+" wrong token", func(t *testing.T) {
			req := httptest.NewRequest(ep.method, ep.path, nil)
			req.Header.Set("Authorization", "Bearer wrong-secret-token")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401 Unauthorized, got %d", rec.Code)
			}
			if rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Errorf("expected WWW-Authenticate: Bearer, got %q", rec.Header().Get("WWW-Authenticate"))
			}
			var body map[string]string
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("invalid json error body: %v", err)
			}
			if !strings.Contains(body["error"], "unauthorized") && !strings.Contains(body["error"], "invalid token") {
				t.Errorf("expected unauthorized error, got %q", body["error"])
			}
		})

		t.Run(ep.method+" "+ep.path+" valid token", func(t *testing.T) {
			req := httptest.NewRequest(ep.method, ep.path, nil)
			req.Header.Set("Authorization", "Bearer super-secret-token")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 OK, got %d", rec.Code)
			}
		})

		t.Run(ep.method+" "+ep.path+" case-insensitive bearer scheme", func(t *testing.T) {
			req := httptest.NewRequest(ep.method, ep.path, nil)
			req.Header.Set("Authorization", "bearer super-secret-token")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 OK, got %d", rec.Code)
			}
		})
	}
}

func TestAuth_ReadEndpoints_DefaultOpen(t *testing.T) {
	cfg := AuthConfig{
		Enabled:     true,
		Token:       "super-secret-token",
		RequireRead: false,
	}

	handler := AuthMiddleware(cfg)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"open"}`))
	}))

	readEndpoints := []string{
		"/api/overview",
		"/api/devices",
		"/api/changes",
		"/api/reports/summary",
		"/api/observations",
		"/api/runtime",
	}

	for _, path := range readEndpoints {
		t.Run("open read "+path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("path %q: expected 200 OK when RequireRead=false, got %d", path, rec.Code)
			}
		})
	}
}

func TestAuth_ReadEndpoints_RequireRead(t *testing.T) {
	cfg := AuthConfig{
		Enabled:     true,
		Token:       "super-secret-token",
		RequireRead: true,
	}

	handler := AuthMiddleware(cfg)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"gated"}`))
	}))

	readEndpoints := []string{
		"/api/overview",
		"/api/devices",
		"/api/changes",
		"/api/reports/summary",
	}

	for _, path := range readEndpoints {
		t.Run("gated read "+path+" without token", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401 Unauthorized for gated read, got %d", rec.Code)
			}
			if rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Errorf("expected WWW-Authenticate: Bearer, got %q", rec.Header().Get("WWW-Authenticate"))
			}
		})

		t.Run("gated read "+path+" with valid token", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Authorization", "Bearer super-secret-token")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 OK for gated read with valid token, got %d", rec.Code)
			}
		})
	}
}

func TestAuth_Exemptions(t *testing.T) {
	cfg := AuthConfig{
		Enabled:     true,
		Token:       "super-secret-token",
		RequireRead: true,
	}

	handler := AuthMiddleware(cfg)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"exempt":true}`))
	}))

	t.Run("health check exempt even when RequireRead=true", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for /api/health, got %d", rec.Code)
		}
	})

	t.Run("static SPA root exempt", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for /, got %d", rec.Code)
		}
	})

	t.Run("static asset path exempt", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/assets/index.js", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for static asset, got %d", rec.Code)
		}
	})

	t.Run("CORS OPTIONS preflight exempt", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/api/changes/ch-1", nil)
		req.Header.Set("Access-Control-Request-Method", "PATCH")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for OPTIONS preflight, got %d", rec.Code)
		}
	})
}

type mockTriageStore struct {
	updated bool
}

func (m *mockTriageStore) Get(ctx context.Context, id string) (core.BehavioralChange, error) {
	if id != "ch-1" {
		return core.BehavioralChange{}, core.ErrChangeNotFound
	}
	return core.BehavioralChange{
		ID:        "ch-1",
		DeviceID:  "dev-1",
		Summary:   "test change",
		Risk:      core.RiskLow,
		Status:    core.StatusDetected,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}, nil
}

func (m *mockTriageStore) UpdateStatus(ctx context.Context, id string, status core.ChangeStatus, now time.Time) (core.BehavioralChange, error) {
	m.updated = true
	return core.BehavioralChange{
		ID:        id,
		DeviceID:  "dev-1",
		Summary:   "test change",
		Risk:      core.RiskLow,
		Status:    status,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

func (m *mockTriageStore) List(ctx context.Context) ([]core.BehavioralChange, error) {
	return []core.BehavioralChange{
		{
			ID:        "ch-1",
			DeviceID:  "dev-1",
			Summary:   "test change",
			Risk:      core.RiskLow,
			Status:    core.StatusDetected,
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		},
	}, nil
}

func TestServer_AuthIntegration(t *testing.T) {
	server, err := New(8080, 5*time.Second, []string{"http://localhost:5173"})
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}

	store := &mockTriageStore{}
	server.RegisterTriage(store)
	server.RegisterChanges(store)

	server.SetAuth(AuthConfig{
		Enabled:     true,
		Token:       "server-auth-token-123",
		RequireRead: false,
	})

	// 1. Mutating endpoint without token -> 401
	{
		body := strings.NewReader(`{"status":"reviewing"}`)
		req := httptest.NewRequest(http.MethodPatch, "/api/changes/ch-1", body)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		server.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("mutating endpoint without token: expected 401, got %d", rec.Code)
		}
		if rec.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Errorf("expected WWW-Authenticate header")
		}
	}

	// 2. Mutating endpoint with valid token -> 200
	{
		body := strings.NewReader(`{"status":"reviewing"}`)
		req := httptest.NewRequest(http.MethodPatch, "/api/changes/ch-1", body)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer server-auth-token-123")
		rec := httptest.NewRecorder()
		server.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("mutating endpoint with token: expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	}

	// 3. Read endpoint without token when RequireRead=false -> 200
	{
		req := httptest.NewRequest(http.MethodGet, "/api/changes", nil)
		rec := httptest.NewRecorder()
		server.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("read endpoint when RequireRead=false: expected 200, got %d", rec.Code)
		}
	}

	// 4. Update auth dynamically to require read -> 401 on read
	server.SetAuth(AuthConfig{
		Enabled:     true,
		Token:       "server-auth-token-123",
		RequireRead: true,
	})

	{
		req := httptest.NewRequest(http.MethodGet, "/api/changes", nil)
		rec := httptest.NewRecorder()
		server.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("read endpoint when RequireRead=true: expected 401, got %d", rec.Code)
		}
	}

	// 5. Read with token when RequireRead=true -> 200
	{
		req := httptest.NewRequest(http.MethodGet, "/api/changes", nil)
		req.Header.Set("Authorization", "Bearer server-auth-token-123")
		rec := httptest.NewRecorder()
		server.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("read endpoint with token when RequireRead=true: expected 200, got %d", rec.Code)
		}
	}

	// 6. CORS preflight for mutating endpoint -> 204 No Content
	{
		req := httptest.NewRequest(http.MethodOptions, "/api/changes/ch-1", nil)
		req.Header.Set("Origin", "http://localhost:5173")
		req.Header.Set("Access-Control-Request-Method", "PATCH")
		req.Header.Set("Access-Control-Request-Headers", "Content-Type, Authorization")
		rec := httptest.NewRecorder()
		server.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("CORS preflight: expected 204 No Content, got %d", rec.Code)
		}
		if !strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
			t.Errorf("expected Access-Control-Allow-Headers to include Authorization, got %q", rec.Header().Get("Access-Control-Allow-Headers"))
		}
	}
}
