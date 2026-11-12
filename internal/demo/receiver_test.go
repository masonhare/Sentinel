package demo_test

import (
	"bytes"
	"context"
	"net/http"
	"path/filepath"
	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
	"project-sentinel/internal/demo"
	"testing"
	"time"
)

func TestIsolatedReceiverProducesMeasuredDeliveryAndFailure(t *testing.T) {
	receiver, err := demo.NewReceiver()
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	ctx := context.Background()
	cfg := demo.SafeConfig(config.Config{Port: 8080}, filepath.Join(t.TempDir(), "receiver.db"))
	cfg.AlertWebhookURL = receiver.URL()
	a, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	dispatcher := a.AlertDispatcher()
	for i := 0; i < 5; i++ {
		id := string(rune('a' + i))
		o := core.Observation{DeviceID: id, Destination: "peer", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: time.Now().UTC()}
		c, err := core.NewBehavioralChange(id, id, "receiver verification", core.RiskHigh, []core.Observation{o}, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		if err = a.ChangeStore().Save(ctx, c); err != nil {
			t.Fatal(err)
		}
		_, err = dispatcher.Dispatch(ctx, []core.BehavioralChange{c})
		if (err != nil) != (i == 4) {
			t.Fatalf("HTTP failure not reflected: %v", err)
		}
		saved, _ := a.ChangeStore().Get(ctx, id)
		want := core.NotificationDelivered
		if i == 4 {
			want = core.NotificationFailed
		}
		if saved.NotificationStatus != want {
			t.Fatalf("incorrect saved delivery: %+v", saved)
		}
	}
	metrics := dispatcher.Diagnostics()
	if metrics.Delivered != 4 || metrics.Failed != 1 || metrics.WebhookAttempts != 5 || metrics.LastLatencyMS <= 0 || metrics.TargetURL != receiver.URL() {
		t.Fatalf("incorrect measured telemetry: %+v", metrics)
	}
	request, _ := http.NewRequest("POST", receiver.URL(), bytes.NewBufferString("bad JSON"))
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 400 {
		t.Fatal("invalid payload accepted")
	}
}
