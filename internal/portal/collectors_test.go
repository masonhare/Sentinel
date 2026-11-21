package portal

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"project-sentinel/internal/health"
	"strings"
	"testing"
	"time"
)

func TestSynchronizedDiagnosticsRespectAccessAndOfflineState(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	u := registerTest(t, s, "diagnostics@example.test")
	ws := own(t, s, u)
	if _, err := s.Pair(ctx, ws); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	s.now = func() time.Time { return now }
	state := CollectorStatus{LastContact: now, CaptureCheckedAt: now, InitialComplete: true, CaptureHealthy: true, Diagnostics: &health.Diagnostics{CheckedAt: now, Collection: health.CollectionDiagnostics{Running: true, Ingested: 123}}}
	save := func() {
		raw, _ := json.Marshal(state)
		if _, err := s.db.Exec(`UPDATE portal_collectors SET status=? WHERE workspace=?`, string(raw), ws); err != nil {
			t.Fatal(err)
		}
	}
	save()
	server := &Server{Store: s}
	get := func(role string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		server.collectorView(rec, httptest.NewRequest("GET", "/api/health/diagnostics", nil), ws, role)
		return rec
	}
	if rec := get("investigator"); rec.Code != 403 {
		t.Fatalf("investigator diagnostics %d", rec.Code)
	}
	if rec := get("owner"); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ingested":123`) {
		t.Fatalf("owner diagnostics %d %s", rec.Code, rec.Body.String())
	}
	// Capture can stop while the collector remains connected.
	state.CaptureHealthy = false
	state.CaptureReason = "Managed dumpcap process stopped"
	save()
	current, err := s.Collector(ctx, ws)
	if err != nil || !current.Connected || current.Status != "Capture inactive" {
		t.Fatalf("capture-only stop %+v %v", current, err)
	}
	s.now = func() time.Time { return now.Add(16 * time.Second) }
	rec := get("owner")
	var result health.Diagnostics
	if err = json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Collection.Running || result.Collection.Ingested != 123 || !strings.Contains(result.Collection.Note, "last synchronized") {
		t.Fatalf("offline telemetry %s %v", rec.Body.String(), err)
	}
}

func TestCollectorFreshnessRotationAndRevocation(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	u := registerTest(t, s, "owner@example.test")
	ws := own(t, s, u)
	first, err := s.Pair(ctx, ws)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	s.now = func() time.Time { return now }
	status := CollectorStatus{Demo: true, LastContact: now, CaptureCheckedAt: now, LastObservation: now, InitialComplete: true, CaptureHealthy: true}
	raw, _ := json.Marshal(status)
	if _, err = s.db.Exec(`UPDATE portal_collectors SET status=? WHERE workspace=?`, string(raw), ws); err != nil {
		t.Fatal(err)
	}
	current, err := s.Collector(ctx, ws)
	if err != nil || !current.Connected || !current.CaptureHealthy || current.Status != "Live collection connected" {
		t.Fatalf("%+v %v", current, err)
	}
	s.now = func() time.Time { return now.Add(16 * time.Second) }
	current, err = s.Collector(ctx, ws)
	if err != nil || current.Connected || current.CaptureHealthy || !strings.Contains(current.Status, "disconnected") {
		t.Fatalf("%+v %v", current, err)
	}
	// A newly received retry is not proof of fresh capture.
	status.LastContact = now.Add(16 * time.Second)
	raw, _ = json.Marshal(status)
	s.db.Exec(`UPDATE portal_collectors SET status=? WHERE workspace=?`, string(raw), ws)
	current, err = s.Collector(ctx, ws)
	if err != nil || !current.Connected || current.CaptureHealthy || !strings.Contains(current.Status, "stale") {
		t.Fatalf("stale queued capture presented as live: %+v %v", current, err)
	}
	second, err := s.Pair(ctx, ws)
	if err != nil || first == second {
		t.Fatal("credential not rotated", err)
	}
	current, err = s.Collector(ctx, ws)
	if err != nil || current.Connected || !current.Demo || current.Status != "Waiting for collector connection" {
		t.Fatalf("rotation status %+v %v", current, err)
	}
	if err = s.RevokeCollector(ctx, ws); err != nil {
		t.Fatal(err)
	}
	current, err = s.Collector(ctx, ws)
	if err != nil || current.Configured || !current.Demo || current.LastObservation.IsZero() {
		t.Fatalf("revocation erased provenance or history metadata: %+v %v", current, err)
	}
}

func TestCaptureStatusDoesNotFlickerWithDashboardBacklog(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	u := registerTest(t, s, "capture@example.test")
	ws := own(t, s, u)
	if _, err := s.Pair(ctx, ws); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	s.now = func() time.Time { return now }
	for _, initialComplete := range []bool{false, true} {
		for _, backlog := range []int64{0, 1, 5000} {
			for _, condition := range []struct {
				healthy bool
				checked time.Time
				want    string
			}{
				{true, now, "Live collection connected"},
				{false, now, "Capture inactive"},
				{true, now.Add(-time.Minute), "Capture status stale / awaiting fresh collector state"},
			} {
				state := CollectorStatus{LastContact: now, CaptureCheckedAt: condition.checked, CaptureHealthy: condition.healthy, InitialComplete: initialComplete, Backlog: backlog}
				raw, _ := json.Marshal(state)
				if _, err := s.db.Exec(`UPDATE portal_collectors SET status=? WHERE workspace=?`, string(raw), ws); err != nil {
					t.Fatal(err)
				}
				got, err := s.Collector(ctx, ws)
				if err != nil || got.Status != condition.want || got.Backlog != backlog || got.InitialComplete != initialComplete {
					t.Fatalf("capture status obscured by sync: %+v %v", got, err)
				}
			}
		}
	}
}
