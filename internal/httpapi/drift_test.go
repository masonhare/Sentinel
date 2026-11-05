package httpapi

import (
	"context"
	"net/http/httptest"
	"project-sentinel/internal/learning"
	"project-sentinel/internal/store"
	"strings"
	"testing"
	"time"
)

func TestDriftActionsRequireAuthAndValidateProposal(t *testing.T) {
	svc, err := learning.New(context.Background(), "", store.NewObservationMemoryStore(), store.NewBaselineMemoryStore())
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	server, _ := New(8080, time.Second, nil)
	server.RegisterLearning(svc, "capture")
	server.SetAuth(AuthConfig{Enabled: true, Token: "analyst"})
	for _, action := range []string{"drift-approve", "drift-dismiss"} {
		for _, auth := range []bool{false, true} {
			req := httptest.NewRequest("POST", "/api/live/learning/"+action, strings.NewReader(`{"target":"missing"}`))
			req.Header.Set("Content-Type", "application/json")
			if auth {
				req.Header.Set("Authorization", "Bearer analyst")
			}
			w := httptest.NewRecorder()
			server.Handler().ServeHTTP(w, req)
			expected := 401
			if auth {
				expected = 400
			}
			if w.Code != expected {
				t.Fatalf("%s auth=%v: %d %s", action, auth, w.Code, w.Body.String())
			}
		}
	}
	req := httptest.NewRequest("GET", "/api/live/learning", nil)
	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"drift"`) {
		t.Fatal(w.Code, w.Body.String())
	}
}
