package app_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"project-sentinel/internal/alert"
	"project-sentinel/internal/app"
	"project-sentinel/internal/collect"
	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
)

type mockAlertSink struct {
	mu     sync.Mutex
	alerts []alert.Alert
	err    error
}

func (s *mockAlertSink) Send(ctx context.Context, a alert.Alert) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	s.alerts = append(s.alerts, a)
	return nil
}

func (s *mockAlertSink) getAlerts() []alert.Alert {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]alert.Alert(nil), s.alerts...)
}

func TestApp_AlertDispatchScheduledAnalysis(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sink := &mockAlertSink{}
	dispatcher := alert.NewDispatcher(
		alert.WithMinRisk(core.RiskMedium),
		alert.WithCooldown(1*time.Hour),
		alert.WithSink(sink),
	)

	scenario := collect.ChangedEvaluationScenarios()[0] // new-device
	shiftedObs := append([]core.Observation(nil), scenario.Observations...)
	for i := range shiftedObs {
		shiftedObs[i].ObservedAt = shiftedObs[i].ObservedAt.Add(24 * time.Hour)
	}

	obsStore := &countingObservationStore{
		ObservationStore: store.NewObservationMemoryStore(),
		savedTwice:       make(chan struct{}),
	}

	cfg := testConfig()
	application := newTestApp(t, cfg,
		app.WithCollector(collect.NewFixtureCollector(shiftedObs)),
		app.WithObservationStore(obsStore),
		app.WithAlertDispatcher(dispatcher),
	)

	if _, err := application.SeedNormalBaselines(ctx); err != nil {
		t.Fatalf("failed to seed normal baselines: %v", err)
	}

	var buf bytes.Buffer
	done, err := application.StartScheduledAnalysis(ctx, 10*time.Millisecond, &buf)
	if err != nil {
		t.Fatalf("StartScheduledAnalysis failed: %v", err)
	}

	select {
	case <-obsStore.savedTwice:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler did not complete two cycles")
	}
	cancel()
	_ = <-done

	// Verify that the alert was dispatched on the first cycle and deduplicated on the second
	alerts := sink.getAlerts()
	if len(alerts) != 1 {
		t.Fatalf("expected exactly 1 alert dispatched (deduplication on 2nd cycle), got %d", len(alerts))
	}
	if alerts[0].DeviceID != "unknown-phone" {
		t.Errorf("expected alert device unknown-phone, got %s", alerts[0].DeviceID)
	}
	if alerts[0].Risk != core.RiskMedium {
		t.Errorf("expected alert risk medium, got %s", alerts[0].Risk)
	}

	output := buf.String()
	if !strings.Contains(output, "scheduled analysis dispatched 1 operational alert(s)") {
		t.Errorf("expected dispatch log message in output: %s", output)
	}
}

func TestApp_AlertDispatchFailureDoesNotHaltScheduledAnalysis(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	failingSink := &mockAlertSink{err: errors.New("remote webhook unavailable")}
	dispatcher := alert.NewDispatcher(
		alert.WithMinRisk(core.RiskMedium),
		alert.WithSink(failingSink),
	)

	scenario := collect.ChangedEvaluationScenarios()[0]
	shiftedObs := append([]core.Observation(nil), scenario.Observations...)
	for i := range shiftedObs {
		shiftedObs[i].ObservedAt = shiftedObs[i].ObservedAt.Add(24 * time.Hour)
	}

	obsStore := &countingObservationStore{
		ObservationStore: store.NewObservationMemoryStore(),
		savedTwice:       make(chan struct{}),
	}

	cfg := testConfig()
	application := newTestApp(t, cfg,
		app.WithCollector(collect.NewFixtureCollector(shiftedObs)),
		app.WithObservationStore(obsStore),
		app.WithAlertDispatcher(dispatcher),
	)

	if _, err := application.SeedNormalBaselines(ctx); err != nil {
		t.Fatalf("failed to seed normal baselines: %v", err)
	}

	var buf bytes.Buffer
	done, err := application.StartScheduledAnalysis(ctx, 10*time.Millisecond, &buf)
	if err != nil {
		t.Fatalf("StartScheduledAnalysis failed: %v", err)
	}

	select {
	case <-obsStore.savedTwice:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler did not continue after alert dispatch failure")
	}
	cancel()
	loopErr := <-done
	if loopErr != nil {
		t.Fatalf("expected loop to terminate cleanly on cancel, got: %v", loopErr)
	}

	output := buf.String()
	if !strings.Contains(output, "scheduled analysis alert dispatch warning:") {
		t.Errorf("expected dispatch warning in output, got: %s", output)
	}
}

func TestApp_WithAlertSinkOption(t *testing.T) {
	sink := &mockAlertSink{}
	cfg := testConfig()
	application := newTestApp(t, cfg, app.WithAlertSink(sink))

	if application.AlertDispatcher() == nil {
		t.Fatal("expected non-nil AlertDispatcher")
	}

	// Dispatch an alert directly via app.DispatchAlerts
	testChange := core.BehavioralChange{
		ID:        "test-change-1",
		DeviceID:  "device-test",
		Risk:      core.RiskHigh,
		Summary:   "High risk change detected",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	dispatched, err := application.DispatchAlerts(context.Background(), []core.BehavioralChange{testChange})
	if err != nil {
		t.Fatalf("DispatchAlerts failed: %v", err)
	}
	if len(dispatched) != 1 {
		t.Fatalf("expected 1 dispatched alert, got %d", len(dispatched))
	}

	alerts := sink.getAlerts()
	if len(alerts) != 1 {
		t.Fatalf("expected sink to receive 1 alert, got %d", len(alerts))
	}
	if alerts[0].DeviceID != "device-test" {
		t.Errorf("got device %s, want device-test", alerts[0].DeviceID)
	}
}

func TestApp_DefaultAlertDispatcherInitialization(t *testing.T) {
	cfg := config.Config{
		ServiceName:     "sentinel-alert-test",
		Environment:     "test",
		AlertMinRisk:    "medium",
		AlertTimeout:    2 * time.Second,
		AlertCooldown:   30 * time.Minute,
		AlertWebhookURL: "https://example.com/webhook",
	}

	application := newTestApp(t, cfg)
	dispatcher := application.AlertDispatcher()
	if dispatcher == nil {
		t.Fatal("expected non-nil AlertDispatcher")
	}
	if dispatcher.MinRisk() != core.RiskMedium {
		t.Errorf("expected min risk medium, got %s", dispatcher.MinRisk())
	}
	if dispatcher.Cooldown() != 30*time.Minute {
		t.Errorf("expected cooldown 30m, got %s", dispatcher.Cooldown())
	}
	if dispatcher.Timeout() != 2*time.Second {
		t.Errorf("expected timeout 2s, got %s", dispatcher.Timeout())
	}
}
