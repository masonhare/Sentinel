package portal

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDiscoverySettingsRequireOwnerAndConnectedCollectorAndAcknowledgement(t *testing.T) {
	store := openTest(t)
	user := registerTest(t, store, "owner@example.test")
	ws := own(t, store, user)
	if _, err := store.Pair(context.Background(), ws); err != nil {
		t.Fatal(err)
	}
	server := New(store, "setup", nil, nil)
	const body = `{"discoverySettings":{"cidr":"","sweepMinutes":30,"recheckMinutes":15,"passiveOnly":true}}`
	call := func(role string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		server.collectorView(w, httptest.NewRequest("POST", "/api/live/learning/discovery-settings", strings.NewReader(body)), ws, role)
		return w
	}
	if w := call("investigator"); w.Code != 403 {
		t.Fatal("investigator allowed", w.Code)
	}
	if w := call("owner"); w.Code != 503 {
		t.Fatal("offline command queued", w.Code)
	}
	state, _ := json.Marshal(CollectorStatus{LastContact: time.Now().UTC(), CaptureCheckedAt: time.Now().UTC(), InitialComplete: true, CaptureHealthy: true})
	if _, err := store.db.Exec(`UPDATE portal_collectors SET status=? WHERE workspace=?`, string(state), ws); err != nil {
		t.Fatal(err)
	}
	finished := make(chan *httptest.ResponseRecorder, 1)
	go func() { finished <- call("owner") }()
	deadline := time.After(2 * time.Second)
	found := false
	for !found {
		server.mu.Lock()
		for _, pending := range server.controls {
			if pending.workspace != ws || pending.command.Action != "discovery-settings" || string(pending.command.Body) != body {
				t.Error("wrong forwarded command", pending.command)
			}
			pending.result <- ControlResult{Code: 200, Body: json.RawMessage(`{"ok":true}`)}
			found = true
		}
		server.mu.Unlock()
		if !found {
			select {
			case <-deadline:
				t.Fatal("command not forwarded")
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	select {
	case w := <-finished:
		if w.Code != 200 {
			t.Fatal("acknowledgement not returned", w.Code, w.Body.String())
		}
	case <-time.After(time.Second):
		t.Fatal("no acknowledgement")
	}
}
