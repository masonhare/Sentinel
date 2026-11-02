package alert_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"project-sentinel/internal/alert"
	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
)

type memorySink struct {
	mu     sync.Mutex
	alerts []alert.Alert
	err    error
}

func (m *memorySink) Send(ctx context.Context, a alert.Alert) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.alerts = append(m.alerts, a)
	return nil
}

func (m *memorySink) getAlerts() []alert.Alert {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]alert.Alert(nil), m.alerts...)
}

func sampleChange(id string, device string, risk core.RiskLevel, status core.ChangeStatus) core.BehavioralChange {
	return core.BehavioralChange{
		ID:       id,
		DeviceID: device,
		Summary:  "Test anomaly detected: 50MB exceeds baseline",
		Risk:     risk,
		Status:   status,
		Evidence: []core.Observation{
			{
				DeviceID:    device,
				Destination: "198.51.100.1",
				Protocol:    "https",
				Bytes:       50000000,
				Connections: 12,
				ObservedAt:  time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC),
			},
		},
		CreatedAt: time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC),
	}
}

func TestWebhookPayloadFormatting(t *testing.T) {
	var receivedBody []byte
	var receivedContentType string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedContentType = r.Header.Get("Content-Type")
		body, _ := io.ReadAll(r.Body)
		receivedBody = body
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	now := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	chg := sampleChange("chg-001", "laptop-a", core.RiskHigh, core.StatusDetected)

	webhook := alert.NewWebhookSink(server.URL, alert.WithWebhookTimeout(2*time.Second))
	dispatcher := alert.NewDispatcher(
		alert.WithMinRisk(core.RiskHigh),
		alert.WithSink(webhook),
		alert.WithNowFunc(func() time.Time { return now }),
	)

	dispatched, err := dispatcher.Dispatch(context.Background(), []core.BehavioralChange{chg})
	if err != nil {
		t.Fatalf("unexpected dispatch error: %v", err)
	}
	if len(dispatched) != 1 {
		t.Fatalf("expected 1 dispatched alert, got %d", len(dispatched))
	}

	if receivedContentType != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", receivedContentType)
	}

	var payload map[string]any
	if err := json.Unmarshal(receivedBody, &payload); err != nil {
		t.Fatalf("failed to decode webhook payload JSON: %v", err)
	}

	if payload["deviceId"] != "laptop-a" {
		t.Errorf("expected deviceId laptop-a, got %v", payload["deviceId"])
	}
	if payload["risk"] != "high" {
		t.Errorf("expected risk high, got %v", payload["risk"])
	}
	if payload["severity"] != "high" {
		t.Errorf("expected severity high, got %v", payload["severity"])
	}
	if payload["changeId"] != "chg-001" {
		t.Errorf("expected changeId chg-001, got %v", payload["changeId"])
	}
	if payload["summary"] != chg.Summary {
		t.Errorf("expected summary %q, got %v", chg.Summary, payload["summary"])
	}
	if payload["text"] == nil || !strings.Contains(payload["text"].(string), "[HIGH] laptop-a:") {
		t.Errorf("expected formatted text field for Slack/chat, got %v", payload["text"])
	}
	if payload["content"] == nil || !strings.Contains(payload["content"].(string), "[HIGH] laptop-a:") {
		t.Errorf("expected formatted content field for Discord, got %v", payload["content"])
	}
	evidence, ok := payload["evidence"].([]any)
	if !ok || len(evidence) != 1 {
		t.Fatalf("expected 1 evidence item in payload, got %v", payload["evidence"])
	}
}

func TestThresholdFiltering(t *testing.T) {
	tests := []struct {
		name          string
		minRisk       core.RiskLevel
		changeRisk    core.RiskLevel
		shouldDeliver bool
	}{
		{"min critical skips high", core.RiskCritical, core.RiskHigh, false},
		{"min critical delivers critical", core.RiskCritical, core.RiskCritical, true},
		{"min high delivers critical", core.RiskHigh, core.RiskCritical, true},
		{"min high delivers high", core.RiskHigh, core.RiskHigh, true},
		{"min high skips medium", core.RiskHigh, core.RiskMedium, false},
		{"min high skips low", core.RiskHigh, core.RiskLow, false},
		{"min medium delivers high", core.RiskMedium, core.RiskHigh, true},
		{"min medium delivers medium", core.RiskMedium, core.RiskMedium, true},
		{"min medium skips low", core.RiskMedium, core.RiskLow, false},
		{"min low delivers all", core.RiskLow, core.RiskLow, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mem := &memorySink{}
			d := alert.NewDispatcher(
				alert.WithMinRisk(tc.minRisk),
				alert.WithSink(mem),
			)
			chg := sampleChange("chg-filter", "dev-1", tc.changeRisk, core.StatusDetected)
			dispatched, err := d.Dispatch(context.Background(), []core.BehavioralChange{chg})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.shouldDeliver && len(dispatched) != 1 {
				t.Fatalf("expected 1 alert delivered, got %d", len(dispatched))
			}
			if !tc.shouldDeliver && len(dispatched) != 0 {
				t.Fatalf("expected 0 alerts delivered, got %d", len(dispatched))
			}
		})
	}
}

func TestDeduplicationAndCooldown(t *testing.T) {
	mem := &memorySink{}
	currentTime := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)
	cooldown := 30 * time.Minute

	d := alert.NewDispatcher(
		alert.WithMinRisk(core.RiskHigh),
		alert.WithCooldown(cooldown),
		alert.WithSink(mem),
		alert.WithNowFunc(func() time.Time { return currentTime }),
	)

	chg := sampleChange("chg-dedup", "laptop-a", core.RiskHigh, core.StatusDetected)

	// Cycle 1 at T0: initial detection should trigger alert
	alerts, err := d.Dispatch(context.Background(), []core.BehavioralChange{chg})
	if err != nil || len(alerts) != 1 {
		t.Fatalf("cycle 1: expected 1 alert, got %d (err: %v)", len(alerts), err)
	}

	// Cycle 2 at T0 + 5m (within cooldown, identical finding): should be suppressed
	currentTime = currentTime.Add(5 * time.Minute)
	alerts, err = d.Dispatch(context.Background(), []core.BehavioralChange{chg})
	if err != nil || len(alerts) != 0 {
		t.Fatalf("cycle 2: expected 0 alerts within cooldown, got %d", len(alerts))
	}

	// Cycle 3 at T0 + 10m (within cooldown, but severity escalates to critical): should alert!
	currentTime = currentTime.Add(5 * time.Minute)
	escalatedChg := chg
	escalatedChg.Risk = core.RiskCritical
	alerts, err = d.Dispatch(context.Background(), []core.BehavioralChange{escalatedChg})
	if err != nil || len(alerts) != 1 {
		t.Fatalf("cycle 3: expected 1 alert on severity escalation, got %d", len(alerts))
	}
	if alerts[0].Risk != core.RiskCritical {
		t.Fatalf("expected critical risk alert, got %s", alerts[0].Risk)
	}

	// Cycle 4 at T0 + 15m (within cooldown with critical risk): should be suppressed
	currentTime = currentTime.Add(5 * time.Minute)
	alerts, err = d.Dispatch(context.Background(), []core.BehavioralChange{escalatedChg})
	if err != nil || len(alerts) != 0 {
		t.Fatalf("cycle 4: expected 0 alerts, got %d", len(alerts))
	}

	// Cycle 5 at T0 + 20m: status reopen test
	reopenMem := &memorySink{}
	dReopen := alert.NewDispatcher(
		alert.WithMinRisk(core.RiskHigh),
		alert.WithCooldown(1*time.Hour),
		alert.WithSink(reopenMem),
		alert.WithNowFunc(func() time.Time { return currentTime }),
	)
	chgExplained := sampleChange("chg-reopen-test", "device-x", core.RiskHigh, core.StatusExplained)
	// Seed initial explained alert
	alerts, _ = dReopen.Dispatch(context.Background(), []core.BehavioralChange{chgExplained})
	if len(alerts) != 1 {
		t.Fatalf("expected initial alert for explained change: %d", len(alerts))
	}
	// Identical explained change within cooldown is suppressed
	alerts, _ = dReopen.Dispatch(context.Background(), []core.BehavioralChange{chgExplained})
	if len(alerts) != 0 {
		t.Fatalf("expected suppressed duplicate: %d", len(alerts))
	}
	// Now status reopens to detected -> must alert!
	chgReopened := sampleChange("chg-reopen-test", "device-x", core.RiskHigh, core.StatusDetected)
	alerts, err = dReopen.Dispatch(context.Background(), []core.BehavioralChange{chgReopened})
	if err != nil || len(alerts) != 1 {
		t.Fatalf("expected alert on status reopen, got %d (err: %v)", len(alerts), err)
	}

	// Cycle 6: cooldown expiration
	// Advance clock beyond 30-minute cooldown
	currentTime = currentTime.Add(45 * time.Minute)
	alerts, err = d.Dispatch(context.Background(), []core.BehavioralChange{escalatedChg})
	if err != nil || len(alerts) != 1 {
		t.Fatalf("cycle 6: expected alert after cooldown expiration, got %d", len(alerts))
	}
}

func TestDispatchFailureResilience(t *testing.T) {
	// A failing sink should return an error, but not prevent working sinks from receiving the alert
	goodSink := &memorySink{}
	failingSink := &memorySink{err: errors.New("connection refused")}

	d := alert.NewDispatcher(
		alert.WithMinRisk(core.RiskHigh),
		alert.WithSinks(failingSink, goodSink),
	)

	chg := sampleChange("chg-resilience", "device-1", core.RiskHigh, core.StatusDetected)
	alerts, err := d.Dispatch(context.Background(), []core.BehavioralChange{chg})

	if err == nil {
		t.Fatal("expected error due to failing sink, got nil")
	}
	if !strings.Contains(err.Error(), "connection refused") {
		t.Errorf("expected 'connection refused' error, got %v", err)
	}
	if len(alerts) != 1 {
		t.Fatalf("expected 1 dispatched alert despite sink error, got %d", len(alerts))
	}
	if len(goodSink.getAlerts()) != 1 {
		t.Fatalf("expected good sink to receive alert despite sibling failure, got %d", len(goodSink.getAlerts()))
	}
}

func TestWebhookHTTPFailureResilience(t *testing.T) {
	// Remote webhook returns 500 Internal Server Error
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	webhook := alert.NewWebhookSink(server.URL, alert.WithWebhookTimeout(time.Second))
	mem := &memorySink{}

	d := alert.NewDispatcher(
		alert.WithMinRisk(core.RiskHigh),
		alert.WithSinks(webhook, mem),
	)

	chg := sampleChange("chg-http-fail", "device-2", core.RiskHigh, core.StatusDetected)
	alerts, err := d.Dispatch(context.Background(), []core.BehavioralChange{chg})

	if err == nil {
		t.Fatal("expected webhook HTTP 500 error, got nil")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Errorf("expected 500 status in error, got %v", err)
	}
	if len(alerts) != 1 {
		t.Fatalf("expected alert record to be returned, got %d", len(alerts))
	}
	if len(mem.getAlerts()) != 1 {
		t.Fatalf("expected memory sink to receive alert despite webhook failure")
	}
}

func TestContextCancellation(t *testing.T) {
	t.Run("pre-canceled context aborts dispatch", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		mem := &memorySink{}
		d := alert.NewDispatcher(alert.WithSink(mem))

		chg := sampleChange("chg-cancel", "device-3", core.RiskHigh, core.StatusDetected)
		_, err := d.Dispatch(ctx, []core.BehavioralChange{chg})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
		if len(mem.getAlerts()) != 0 {
			t.Fatal("expected no alerts to be sent with canceled context")
		}
	})

	t.Run("slow webhook canceled by request context", func(t *testing.T) {
		serverStarted := make(chan struct{}, 1)
		releaseServer := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case serverStarted <- struct{}{}:
			default:
			}
			select {
			case <-releaseServer:
			case <-r.Context().Done():
			}
		}))
		defer func() {
			close(releaseServer)
			server.Close()
		}()

		ctx, cancel := context.WithCancel(context.Background())
		webhook := alert.NewWebhookSink(server.URL, alert.WithWebhookTimeout(5*time.Second))

		var dispatchErr error
		done := make(chan struct{})
		go func() {
			d := alert.NewDispatcher(alert.WithSink(webhook))
			_, dispatchErr = d.Dispatch(ctx, []core.BehavioralChange{sampleChange("chg-slow", "device-4", core.RiskHigh, core.StatusDetected)})
			close(done)
		}()

		<-serverStarted
		cancel()

		select {
		case <-done:
			if !errors.Is(dispatchErr, context.Canceled) {
				t.Fatalf("expected context.Canceled, got %v", dispatchErr)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("dispatch did not unblock on context cancellation")
		}
	})
}

func TestWebhookStrictTimeout(t *testing.T) {
	// Remote server hangs longer than timeout, but webhook timeout should abort request
	releaseServer := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-releaseServer:
		case <-r.Context().Done():
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer func() {
		close(releaseServer)
		server.Close()
	}()

	webhook := alert.NewWebhookSink(server.URL, alert.WithWebhookTimeout(25*time.Millisecond))
	chg := sampleChange("chg-timeout", "device-5", core.RiskHigh, core.StatusDetected)

	start := time.Now()
	err := webhook.Send(context.Background(), alert.NewAlert(chg, start))
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected timeout error, got nil")
	}
	if elapsed > 200*time.Millisecond {
		t.Fatalf("webhook took %v to timeout, expected <= 200ms", elapsed)
	}
}

func TestLogSinkStructuredOutput(t *testing.T) {
	var buf bytes.Buffer
	logSink := alert.NewLogSink(&buf)

	chg := sampleChange("chg-log", "camera-1", core.RiskCritical, core.StatusDetected)
	alertObj := alert.NewAlert(chg, time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC))

	if err := logSink.Send(context.Background(), alertObj); err != nil {
		t.Fatalf("unexpected log sink error: %v", err)
	}

	line := buf.String()
	if !strings.HasSuffix(line, "\n") {
		t.Errorf("expected newline terminated JSON, got %q", line)
	}

	var parsed map[string]any
	if err := json.Unmarshal([]byte(line), &parsed); err != nil {
		t.Fatalf("failed to parse log line JSON: %v", err)
	}

	if parsed["deviceId"] != "camera-1" {
		t.Errorf("expected deviceId camera-1, got %v", parsed["deviceId"])
	}
	if parsed["risk"] != "critical" {
		t.Errorf("expected risk critical, got %v", parsed["risk"])
	}
	if parsed["changeId"] != "chg-log" {
		t.Errorf("expected changeId chg-log, got %v", parsed["changeId"])
	}
}

func TestDispatcher_NotificationStatusStoreIntegration(t *testing.T) {
	ctx := context.Background()
	chStore := store.NewChangeMemoryStore()

	change := sampleChange("chg-notif-1", "device-1", core.RiskHigh, core.StatusDetected)
	if err := chStore.Save(ctx, change); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	sink := &memorySink{}
	now := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	clock := now
	d := alert.NewDispatcher(
		alert.WithMinRisk(core.RiskMedium),
		alert.WithCooldown(time.Hour),
		alert.WithSink(sink),
		alert.WithStore(chStore),
		alert.WithNowFunc(func() time.Time { return clock }),
	)

	// 1. Initial qualifying dispatch -> NotificationDelivered
	alerts, err := d.Dispatch(ctx, []core.BehavioralChange{change})
	if err != nil {
		t.Fatalf("Dispatch failed: %v", err)
	}
	if len(alerts) != 1 {
		t.Fatalf("expected 1 alert dispatched, got %d", len(alerts))
	}

	stored, err := chStore.Get(ctx, "chg-notif-1")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if stored.NotificationStatus != core.NotificationDelivered {
		t.Errorf("expected status delivered, got %q", stored.NotificationStatus)
	}
	if !stored.NotifiedAt.Equal(now) {
		t.Errorf("expected NotifiedAt %v, got %v", now, stored.NotifiedAt)
	}
	if stored.NotificationError != "" {
		t.Errorf("expected empty NotificationError, got %q", stored.NotificationError)
	}

	// 2. Duplicate dispatch within cooldown -> NotificationSuppressedCooldown
	clock = clock.Add(10 * time.Minute)
	alerts, err = d.Dispatch(ctx, []core.BehavioralChange{change})
	if err != nil {
		t.Fatalf("Dispatch during cooldown failed: %v", err)
	}
	if len(alerts) != 0 {
		t.Fatalf("expected 0 alerts during cooldown, got %d", len(alerts))
	}

	stored, err = chStore.Get(ctx, "chg-notif-1")
	if err != nil {
		t.Fatalf("Get after cooldown dispatch failed: %v", err)
	}
	if stored.NotificationStatus != core.NotificationSuppressedCooldown {
		t.Errorf("expected status suppressed_cooldown, got %q", stored.NotificationStatus)
	}
	if !stored.NotifiedAt.Equal(clock) {
		t.Errorf("expected NotifiedAt %v, got %v", clock, stored.NotifiedAt)
	}
}

func TestDispatcher_RetryHandlingAfterFailure(t *testing.T) {
	ctx := context.Background()
	chStore := store.NewChangeMemoryStore()

	change := sampleChange("chg-retry-1", "device-retry", core.RiskHigh, core.StatusDetected)
	if err := chStore.Save(ctx, change); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	now := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	clock := now
	flakySink := &memorySink{err: errors.New("upstream sink unavailable")}

	d := alert.NewDispatcher(
		alert.WithMinRisk(core.RiskMedium),
		alert.WithCooldown(time.Hour),
		alert.WithSink(flakySink),
		alert.WithStore(chStore),
		alert.WithNowFunc(func() time.Time { return clock }),
	)

	// 1. Dispatch fails -> NotificationFailed
	_, err := d.Dispatch(ctx, []core.BehavioralChange{change})
	if err == nil {
		t.Fatal("expected dispatch error from flaky sink")
	}

	stored, err := chStore.Get(ctx, "chg-retry-1")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if stored.NotificationStatus != core.NotificationFailed {
		t.Errorf("expected failed status, got %q", stored.NotificationStatus)
	}
	if !strings.Contains(stored.NotificationError, "upstream sink unavailable") {
		t.Errorf("expected error message recorded, got %q", stored.NotificationError)
	}

	// 2. Retry within cooldown period (advance 5 mins):
	// Because previous attempt failed, cooldown must NOT suppress the retry!
	clock = clock.Add(5 * time.Minute)
	flakySink.mu.Lock()
	flakySink.err = nil // Fix the sink
	flakySink.mu.Unlock()

	alerts, err := d.Dispatch(ctx, []core.BehavioralChange{change})
	if err != nil {
		t.Fatalf("retry dispatch failed: %v", err)
	}
	if len(alerts) != 1 {
		t.Fatalf("expected 1 alert on retry (not blocked by cooldown), got %d", len(alerts))
	}

	stored, err = chStore.Get(ctx, "chg-retry-1")
	if err != nil {
		t.Fatalf("Get after successful retry failed: %v", err)
	}
	if stored.NotificationStatus != core.NotificationDelivered {
		t.Errorf("expected delivered status on retry success, got %q", stored.NotificationStatus)
	}
	if stored.NotificationError != "" {
		t.Errorf("expected cleared error detail, got %q", stored.NotificationError)
	}

	// 3. Now that retry succeeded, subsequent attempt within cooldown IS suppressed!
	clock = clock.Add(5 * time.Minute)
	alerts, err = d.Dispatch(ctx, []core.BehavioralChange{change})
	if err != nil {
		t.Fatalf("dispatch after success failed: %v", err)
	}
	if len(alerts) != 0 {
		t.Fatalf("expected suppressed duplicate after success, got %d", len(alerts))
	}
	stored, err = chStore.Get(ctx, "chg-retry-1")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if stored.NotificationStatus != core.NotificationSuppressedCooldown {
		t.Errorf("expected suppressed_cooldown status, got %q", stored.NotificationStatus)
	}
}

func TestDispatcher_SendTestAlert(t *testing.T) {
	ctx := context.Background()

	t.Run("no sinks configured", func(t *testing.T) {
		d := alert.NewDispatcher()
		res, err := d.SendTestAlert(ctx)
		if err == nil {
			t.Fatal("expected error with no sinks")
		}
		if res.Success {
			t.Error("expected Success to be false")
		}
		if res.Sinks != 0 {
			t.Errorf("expected Sinks 0, got %d", res.Sinks)
		}
	})

	t.Run("success with sink", func(t *testing.T) {
		mem := &memorySink{}
		d := alert.NewDispatcher(alert.WithSink(mem))
		res, err := d.SendTestAlert(ctx)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Success {
			t.Error("expected Success to be true")
		}
		if res.Sinks != 1 {
			t.Errorf("expected Sinks 1, got %d", res.Sinks)
		}
		if len(mem.getAlerts()) != 1 {
			t.Fatalf("expected 1 test alert in sink, got %d", len(mem.getAlerts()))
		}
		testAlert := mem.getAlerts()[0]
		if !strings.Contains(testAlert.Summary, "Test") && !strings.Contains(testAlert.Summary, "test") {
			t.Errorf("expected test alert summary, got %q", testAlert.Summary)
		}
	})

	t.Run("sink failure", func(t *testing.T) {
		errSink := &memorySink{err: errors.New("test webhook timeout")}
		d := alert.NewDispatcher(alert.WithSink(errSink))
		res, err := d.SendTestAlert(ctx)
		if err == nil {
			t.Fatal("expected error from failing sink")
		}
		if res.Success {
			t.Error("expected Success false on failure")
		}
		if !strings.Contains(res.Error, "test webhook timeout") {
			t.Errorf("expected error message in result, got %q", res.Error)
		}
	})
}
