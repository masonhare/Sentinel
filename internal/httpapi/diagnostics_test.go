package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
	"testing"
	"time"
)

func TestDiagnosticsMemoryAndAuthentication(t *testing.T) {
	a, err := app.New(config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	s, _ := New(8080, time.Second, nil)
	s.RegisterDiagnostics(a)
	s.SetAuth(AuthConfig{Enabled: true, Token: "test", RequireRead: true})
	for _, token := range []string{"", "test"} {
		r := httptest.NewRequest("GET", "/api/health/diagnostics", nil)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if token == "" {
			if w.Code != 401 {
				t.Fatal(w.Code)
			}
			continue
		}
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		var data map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		if data["storage"].(map[string]any)["mode"] != "memory" || data["uptimeSeconds"].(float64) > 60 {
			t.Fatal(data)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.Diagnostics(ctx); err == nil {
		t.Fatal("cancellation ignored")
	}
}
