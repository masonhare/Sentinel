package httpapi

import (
	"context"
	"errors"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/learning"
	"project-sentinel/internal/store"
)

func TestLearningAPIHeartbeatAndMutations(t *testing.T) {
	svc, err := learning.New(context.Background(), "", store.NewObservationMemoryStore(), store.NewBaselineMemoryStore())
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	s, _ := New(8080, time.Second, nil)
	s.RegisterLearning(svc, "private-capture-token")
	call := func(method, path, body, token string, want int) {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Sentinel-Capture", token)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "private-capture-token") {
			t.Fatal("capture token exposed")
		}
	}
	_, network, _ := net.ParseCIDR("10.77.0.0/24")
	svc.SetDiscoveryNetworks(func() []*net.IPNet { return []*net.IPNet{network} })
	call("POST", "/api/live/learning/discovery-settings", `{}`, "", 400)
	call("POST", "/api/live/learning/discovery-settings", `{"discoverySettings":{"cidr":"10.78.0.0/24","sweepMinutes":10,"recheckMinutes":5}}`, "", 400)
	call("POST", "/api/live/learning/discovery-settings", `{"discoverySettings":{"cidr":"10.77.0.0/25","sweepMinutes":30,"recheckMinutes":15,"passiveOnly":true}}`, "", 200)
	call("GET", "/api/live/learning", "", "", 200)
	call("POST", "/api/live/learning/start", `{"mode":"demo"}`, "", 409)
	call("POST", "/api/live/learning/heartbeat", `{"runId":"capture-1"}`, "", 403)
	call("POST", "/api/live/learning/heartbeat", `{"runId":"capture-1"}`, "private-capture-token", 200)
	call("POST", "/api/live/learning/start", `{"mode":"demo"}`, "", 200)
	call("POST", "/api/live/learning/start", `{"mode":"demo"}`, "", 409)
	call("POST", "/api/live/learning/review", `{}`, "", 409)
	call("POST", "/api/live/learning/cancel", `{}`, "", 200)
	call("POST", "/api/live/learning/start", `{"mode":"wrong"}`, "", 400)
	call("POST", "/api/live/learning/start", `{"mode":"demo","unknown":true}`, "", 400)
	call("POST", "/api/live/learning/start", `{"mode":"demo"} {}`, "", 400)
	call("GET", "/api/live/learning/start", "", "", 405)
}

func TestLearningStorageErrorsAreSanitized(t *testing.T) {
	w := httptest.NewRecorder()
	learningFailure(w, errors.New("private/database/path: failed SQL statement"))
	if w.Code != 500 || strings.Contains(w.Body.String(), "private") || strings.Contains(w.Body.String(), "SQL") {
		t.Fatalf("unsafe failure: %d %s", w.Code, w.Body.String())
	}
}
