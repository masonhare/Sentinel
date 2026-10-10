package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
	"project-sentinel/internal/evaluate"
	"project-sentinel/internal/httpapi"
)

// Exercise fixture ingestion and review writes over HTTP, close every store,
// then verify persistent data through a fresh application and HTTP server.
func TestReleaseSmokeSQLiteRestart(t *testing.T) {
	cfg := config.Config{ServiceName: "release-smoke", Environment: "test", Port: 8080, Timeout: 3 * time.Second, DatabasePath: filepath.Join(t.TempDir(), "release.db"), CollectorSource: "fixture", FixtureScenario: "volume-spike"}
	start := func() (*app.App, *httptest.Server) {
		t.Helper()
		application, err := app.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { application.Close() })
		if err := application.Run(context.Background(), io.Discard); err != nil {
			t.Fatal(err)
		}
		api, err := httpapi.New(cfg.Port, cfg.Timeout, nil)
		if err != nil {
			t.Fatal(err)
		}
		api.RegisterHealth(application, cfg.Environment)
		api.RegisterDevices(application.ObservationStore(), application.ChangeStore())
		api.RegisterObservations(application.ObservationStore())
		api.RegisterBaselines(application.BaselineStore())
		api.RegisterChanges(application.ChangeStore())
		api.RegisterTriage(application.ChangeStore())
		api.RegisterRuntime(cfg)
		api.RegisterEvaluation()
		server := httptest.NewServer(api.Handler())
		t.Cleanup(server.Close)
		return application, server
	}
	request := func(server *httptest.Server, method, path, body string, target any) {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		client := server.Client()
		client.Timeout = 5 * time.Second
		response, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			data, _ := io.ReadAll(response.Body)
			t.Fatalf("%s %s: %d %s", method, path, response.StatusCode, data)
		}
		if err := json.NewDecoder(response.Body).Decode(target); err != nil {
			t.Fatal(err)
		}
	}
	application, server := start()
	observationPath := "/api/observations?deviceId=laptop-a&start=2026-09-22T09:00:00Z&end=2026-09-22T10:00:00Z"
	var beforeObservations []map[string]any
	request(server, "GET", observationPath, "", &beforeObservations)
	if len(beforeObservations) != 1 || beforeObservations[0]["bytes"] != float64(92000000) {
		t.Fatalf("ingestion failed: %+v", beforeObservations)
	}
	var beforeBaseline map[string]any
	request(server, "GET", "/api/baselines/laptop-a", "", &beforeBaseline)
	var findings []struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	request(server, "GET", "/api/changes", "", &findings)
	if len(findings) != 1 {
		t.Fatalf("expected fixture finding, got %+v", findings)
	}
	findingPath := "/api/changes/" + findings[0].ID
	var reviewed map[string]any
	request(server, "PATCH", findingPath, `{"status":"explained"}`, &reviewed)
	if reviewed["status"] != "explained" {
		t.Fatalf("review not saved: %+v", reviewed)
	}
	server.Close()
	if err := application.Close(); err != nil {
		t.Fatal(err)
	}
	// No collector on reopen: data must come from SQLite, not fixture reseeding.
	cfg.CollectorSource = "none"
	cfg.FixtureScenario = ""
	_, server = start()
	var health struct {
		Ready bool `json:"ready"`
	}
	request(server, "GET", "/api/health", "", &health)
	if !health.Ready {
		t.Fatal("service not ready after reopen")
	}
	var afterObservations []map[string]any
	request(server, "GET", observationPath, "", &afterObservations)
	var afterBaseline, afterReview map[string]any
	request(server, "GET", "/api/baselines/laptop-a", "", &afterBaseline)
	request(server, "GET", findingPath, "", &afterReview)
	if !reflect.DeepEqual(beforeObservations, afterObservations) || !reflect.DeepEqual(beforeBaseline, afterBaseline) || !reflect.DeepEqual(reviewed, afterReview) {
		t.Fatal("observations, baseline, or review changed across restart")
	}
	var devices []struct {
		DeviceID   string `json:"deviceId"`
		TotalBytes int64  `json:"totalBytes"`
	}
	request(server, "GET", "/api/devices", "", &devices)
	if len(devices) != 1 || devices[0].DeviceID != "laptop-a" || devices[0].TotalBytes != 92000000 {
		t.Fatalf("inventory not restored: %+v", devices)
	}
	var runtime map[string]any
	request(server, "GET", "/api/runtime", "", &runtime)
	for _, field := range []string{"observationStorage", "baselineStorage", "findingStorage"} {
		if runtime[field] != "sqlite" {
			t.Fatalf("%s not sqlite: %+v", field, runtime)
		}
	}
	var evaluation evaluate.Report
	request(server, "GET", "/api/evaluation", "", &evaluation)
	if evaluation.Totals != (evaluate.Metrics{ExpectedChanges: 4, DetectedChanges: 4, TruePositives: 4}) || len(evaluation.Scenarios) != 5 {
		t.Fatalf("evaluation regression: %+v", evaluation)
	}
	// Evaluation must remain isolated from the application's durable findings.
	var afterEvaluation map[string]any
	request(server, "GET", findingPath, "", &afterEvaluation)
	if !reflect.DeepEqual(reviewed, afterEvaluation) {
		t.Fatal("evaluation changed stored review")
	}
}
