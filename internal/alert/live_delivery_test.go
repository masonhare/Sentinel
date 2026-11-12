package alert_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"project-sentinel/internal/alert"
	"project-sentinel/internal/core"
	"project-sentinel/internal/report"
	"project-sentinel/internal/store"
	"sync/atomic"
	"testing"
	"time"
)

func TestLiveWebhookOutcomesPersistAndExport(t *testing.T) {
	for _, tc := range []struct {
		name  string
		code  int
		delay time.Duration
		want  core.NotificationStatus
	}{{"success", 204, 0, core.NotificationDelivered}, {"rejection", 503, 0, core.NotificationFailed}, {"timeout", 204, 150 * time.Millisecond, core.NotificationFailed}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			var requests atomic.Int32
			receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if tc.delay > 0 {
					select {
					case <-time.After(tc.delay):
					case <-r.Context().Done():
						return
					}
				}
				w.WriteHeader(tc.code)
			}))
			defer receiver.Close()
			path := filepath.Join(t.TempDir(), "live.db")
			obs, err := store.OpenSQLiteObservationStore(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			defer obs.Close()
			bases, err := store.OpenSQLiteBaselineStore(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			defer bases.Close()
			changes, err := store.OpenSQLiteChangeStore(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			defer changes.Close()
			at := time.Now().UTC()
			o := core.Observation{DeviceID: "10.20.1.2", Destination: "peer", Protocol: "https", Bytes: 100, ObservedAt: at}
			if err = obs.SaveObservations(ctx, []core.Observation{o}); err != nil {
				t.Fatal(err)
			}
			c, err := core.NewBehavioralChange("live-alert", o.DeviceID, "Observed deviation", core.RiskHigh, []core.Observation{o}, at)
			if err != nil {
				t.Fatal(err)
			}
			if err = changes.Save(ctx, c); err != nil {
				t.Fatal(err)
			}
			d := alert.NewDispatcher(alert.WithStore(changes), alert.WithSink(alert.NewWebhookSink(receiver.URL, alert.WithWebhookTimeout(50*time.Millisecond))), alert.WithMinRisk(core.RiskMedium), alert.WithCooldown(time.Hour))
			_, err = d.Dispatch(ctx, []core.BehavioralChange{c})
			if (err != nil) != (tc.want == core.NotificationFailed) {
				t.Fatalf("dispatch error: %v", err)
			}
			saved, err := changes.Get(ctx, c.ID)
			if err != nil || saved.NotificationStatus != tc.want {
				t.Fatalf("saved outcome: %+v %v", saved, err)
			}
			metrics := d.Diagnostics()
			if metrics.WebhookAttempts != 1 || metrics.LastLatencyMS <= 0 || requests.Load() != 1 {
				t.Fatalf("HTTP metrics: %+v", metrics)
			}
			audit, err := report.GenerateWithScope(ctx, obs, bases, changes, nil, at.Add(-time.Hour), at.Add(time.Hour), at, true)
			if err != nil || len(audit.Findings) != 1 || audit.Findings[0].NotificationStatus != tc.want || audit.Consistency != "sqlite_snapshot" {
				t.Fatalf("audit outcome: %+v %v", audit, err)
			}
			if tc.want == core.NotificationDelivered {
				if _, err = d.Dispatch(ctx, []core.BehavioralChange{c}); err != nil {
					t.Fatal(err)
				}
				saved, _ = changes.Get(ctx, c.ID)
				if saved.NotificationStatus != core.NotificationSuppressedCooldown || requests.Load() != 1 {
					t.Fatal("cooldown sent another HTTP request")
				}
			}
			low := c
			low.ID = "policy-excluded"
			low.Risk = core.RiskLow
			if err = changes.Save(ctx, low); err != nil {
				t.Fatal(err)
			}
			if _, err = d.Dispatch(ctx, []core.BehavioralChange{low}); err != nil {
				t.Fatal(err)
			}
			saved, _ = changes.Get(ctx, low.ID)
			if saved.NotificationStatus != core.NotificationExcludedPolicy || saved.NotificationError == "" {
				t.Fatal("policy exclusion missing")
			}
		})
	}
}
