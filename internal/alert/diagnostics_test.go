package alert

import (
	"context"
	"net/http"
	"net/http/httptest"
	"project-sentinel/internal/core"
	"testing"
	"time"
)

func TestWebhookTelemetryTracksSuccessAndFailure(t *testing.T) {
	for _, code := range []int{200, 500} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
		d := NewDispatcher(WithSink(NewWebhookSink(s.URL)))
		_, err := d.Dispatch(context.Background(), []core.BehavioralChange{{ID: "test", DeviceID: "device", Summary: "test", Risk: core.RiskHigh, Status: core.StatusDetected, CreatedAt: time.Now()}})
		s.Close()
		m := d.Diagnostics()
		if m.Queued != 1 || m.WebhookAttempts != 1 || m.LastAttempt.IsZero() {
			t.Fatal(m)
		}
		if m.TargetURL != s.URL {
			t.Fatalf("expected target URL %s, got %s", s.URL, m.TargetURL)
		}
		if code == 200 {
			if err != nil || m.Delivered != 1 || m.Failed != 0 || m.LastDelivery.IsZero() {
				t.Fatal(m, err)
			}
		} else if err == nil || m.Failed != 1 || m.Delivered != 0 {
			t.Fatal(m, err)
		}
	}
}
