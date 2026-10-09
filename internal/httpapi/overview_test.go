package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
)

func TestOverviewAggregatesMemoryAndSQLite(t *testing.T) {
	for _, mode := range []string{"memory", "sqlite"} {
		t.Run(mode, func(t *testing.T) {
			cfg := config.Config{ServiceName: "sentinel"}
			if mode == "sqlite" {
				cfg.DatabasePath = filepath.Join(t.TempDir(), "overview.db")
			}
			a, err := app.New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			ctx := context.Background()
			start := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
			end := start.Add(24 * time.Hour)
			items := []core.Observation{
				{DeviceID: "a", Destination: "peer", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: start},
				{DeviceID: "a", Destination: "peer", Protocol: "https", Bytes: 200, Connections: 2, ObservedAt: start.Add(time.Hour)},
				{DeviceID: "a", Destination: "peer", Protocol: "https", Bytes: 900, Connections: 9, ObservedAt: end},
				{DeviceID: "b", Destination: "peer", Protocol: "dns", Bytes: 500, Connections: 5, ObservedAt: start.Add(-time.Nanosecond)},
			}
			if err := a.ObservationStore().SaveObservations(ctx, items); err != nil {
				t.Fatal(err)
			}
			baseline := core.BaselineSnapshot{DeviceID: "a", LearnedFrom: start.Add(-time.Hour), LearnedUntil: start, BuiltAt: start, MeasurementWindow: time.Hour}
			if err := a.BaselineStore().Save(ctx, baseline); err != nil {
				t.Fatal(err)
			}
			for i, now := range []time.Time{start, end} {
				change, err := core.NewBehavioralChange([]string{"one", "two"}[i], "a", "change", core.RiskMedium, items[:1], now)
				if err != nil {
					t.Fatal(err)
				}
				if i == 1 {
					change.Status = core.StatusExplained
				}
				if err := a.ChangeStore().Save(ctx, change); err != nil {
					t.Fatal(err)
				}
			}
			s, _ := New(8080, time.Second, nil)
			s.RegisterOverview(a.ObservationStore(), a.BaselineStore(), a.ChangeStore())
			server := httptest.NewServer(s.Handler())
			defer server.Close()
			response, err := server.Client().Get(server.URL + "/api/overview?start=2026-10-01T00:00:00Z&end=2026-10-02T00:00:00Z")
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			var report overviewResponse
			if err := json.NewDecoder(response.Body).Decode(&report); err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != 200 || response.Header.Get("Cache-Control") != "no-store" {
				t.Fatalf("response %d", response.StatusCode)
			}
			if report.KnownDevices != 2 || report.ObservedDevices != 1 || report.TotalBytes != 300 || report.TotalConnections != 3 || report.DevicesWithBaseline != 1 || report.OpenChanges != 1 || report.ChangesInWindow != 1 {
				t.Fatalf("unexpected totals: %+v", report)
			}
			if len(report.Activity) != 24 || report.Activity[0].Bytes != 100 || report.Activity[1].Bytes != 200 || !report.Activity[23].Start.Equal(start.Add(23*time.Hour)) {
				t.Fatalf("unexpected buckets: %+v", report.Activity)
			}
		})
	}
}

type failingOverviewObservations struct {
	core.ObservationStore
	err          error
	queryFailure bool
}

func (s failingOverviewObservations) ListDevices(ctx context.Context) ([]core.DeviceTraffic, error) {
	if !s.queryFailure {
		return nil, s.err
	}
	return []core.DeviceTraffic{{DeviceID: "a"}}, nil
}
func (s failingOverviewObservations) ListObservations(context.Context, string, time.Time, time.Time) ([]core.Observation, error) {
	return nil, s.err
}

type failingOverviewBaseline struct{ err error }

func (b failingOverviewBaseline) GetCurrent(context.Context, string) (core.BaselineSnapshot, error) {
	return core.BaselineSnapshot{}, b.err
}

func TestOverviewValidationEmptyAndFailures(t *testing.T) {
	for _, tc := range []struct {
		name, path, method   string
		err                  error
		queryFailure, cancel bool
		status               int
	}{
		{"empty", "/api/overview", "GET", nil, false, false, 200},
		{"method", "/api/overview", "POST", nil, false, false, 405},
		{"missing end", "/api/overview?start=2026-10-01T00:00:00Z", "GET", nil, false, false, 400},
		{"short window", "/api/overview?start=2026-10-01T00:00:00Z&end=2026-10-01T01:00:00Z", "GET", nil, false, false, 400},
		{"duplicate", "/api/overview?start=x&start=y", "GET", nil, false, false, 400},
		{"unknown filter", "/api/overview?deviceId=a", "GET", nil, false, false, 400},
		{"storage", "/api/overview", "GET", errors.New("private details"), false, false, 500},
		{"observation failure", "/api/overview", "GET", errors.New("private details"), true, false, 500},
		{"deadline", "/api/overview", "GET", context.DeadlineExceeded, false, false, 503},
		{"canceled", "/api/overview", "GET", nil, false, true, 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var observations core.ObservationStore = store.NewObservationMemoryStore()
			if tc.err != nil {
				observations = failingOverviewObservations{observations, tc.err, tc.queryFailure}
			}
			s, _ := New(8080, time.Second, nil)
			s.RegisterOverview(observations, store.NewBaselineMemoryStore(), store.NewChangeStore())
			r := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.cancel {
				ctx, cancel := context.WithCancel(r.Context())
				cancel()
				r = r.WithContext(ctx)
			}
			w := httptest.NewRecorder()
			s.Router.ServeHTTP(w, r)
			if w.Code != tc.status || !json.Valid(w.Body.Bytes()) || strings.Contains(w.Body.String(), "private") {
				t.Fatalf("response %d %s", w.Code, w.Body.String())
			}
			if tc.status == 200 {
				var report overviewResponse
				json.Unmarshal(w.Body.Bytes(), &report)
				if len(report.Activity) != 24 || report.TotalBytes != 0 {
					t.Fatal("bad empty overview")
				}
			}
		})
	}

	obs := store.NewObservationMemoryStore()
	obs.SaveObservations(context.Background(), []core.Observation{{DeviceID: "a", Destination: "peer", Protocol: "dns", ObservedAt: time.Now().UTC()}})
	s, _ := New(8080, time.Second, nil)
	s.RegisterOverview(obs, failingOverviewBaseline{errors.New("private baseline error")}, store.NewChangeStore())
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/overview", nil))
	if w.Code != 500 || strings.Contains(w.Body.String(), "private") {
		t.Fatalf("baseline failure %d %s", w.Code, w.Body.String())
	}
}
