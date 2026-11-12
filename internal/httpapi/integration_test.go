package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
	"project-sentinel/internal/httpapi"
)

// These tests use public application/transport APIs and a real HTTP client,
// rather than internal response structs or direct handler calls.
func TestAPIIntegrationWorkflow(t *testing.T) {
	for _, storage := range []string{"memory", "sqlite"} {
		t.Run(storage, func(t *testing.T) {
			cfg := config.Config{ServiceName: "sentinel", Environment: "test", FixtureScenario: "volume-spike", Port: 8080, Timeout: time.Second}
			if storage == "sqlite" {
				cfg.DatabasePath = filepath.Join(t.TempDir(), "sentinel.db")
			}
			a, err := app.New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			if err := a.Run(context.Background(), io.Discard); err != nil {
				t.Fatal(err)
			}
			s, err := httpapi.New(cfg.Port, cfg.Timeout, []string{"http://localhost:5173"})
			if err != nil {
				t.Fatal(err)
			}
			s.RegisterHealth(a, cfg.Environment)
			s.RegisterChanges(a.ChangeStore())
			s.RegisterTriage(a.ChangeStore())
			s.RegisterBaselines(a.BaselineStore())
			s.RegisterObservations(a.ObservationStore())
			s.RegisterDevices(a.ObservationStore(), a.ChangeStore())
			server := httptest.NewServer(s.Handler())
			defer server.Close()
			client := server.Client()
			client.Timeout = 3 * time.Second
			request := func(method, path, body string, status int) []byte {
				t.Helper()
				r, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				r.Header.Set("Origin", "http://localhost:5173")
				if body != "" {
					r.Header.Set("Content-Type", "application/json")
				}
				response, err := client.Do(r)
				if err != nil {
					t.Fatal(err)
				}
				defer response.Body.Close()
				data, err := io.ReadAll(response.Body)
				if err != nil {
					t.Fatal(err)
				}
				if response.StatusCode != status {
					t.Fatalf("%s %s: %d %s", method, path, response.StatusCode, data)
				}
				if response.Header.Get("Content-Type") != "application/json" || !json.Valid(data) {
					t.Fatalf("non-JSON response: %s", data)
				}
				if response.Header.Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
					t.Fatal("missing CORS header")
				}
				return data
			}
			health := contractObject(t, request("GET", "/api/health", "", 200), "service", "environment", "ready", "message", "checked")
			if string(health["ready"]) != "true" {
				t.Fatal("service unready")
			}
			contractTime(t, health["checked"])
			var findings []json.RawMessage
			if err := json.Unmarshal(request("GET", "/api/changes?deviceId=laptop-a&risk=medium&status=detected", "", 200), &findings); err != nil {
				t.Fatal(err)
			}
			if len(findings) != 1 {
				t.Fatalf("expected fixture finding, got %d", len(findings))
			}
			original := contractObject(t, findings[0], "id", "deviceId", "summary", "evidence", "risk", "status", "createdAt", "updatedAt", "notes", "reviewedBy", "notesUpdatedAt", "detectedBaseline", "riskAssessment", "notificationStatus", "notifiedAt")
			var id string
			if err := json.Unmarshal(original["id"], &id); err != nil {
				t.Fatal(err)
			}
			contractTime(t, original["createdAt"])
			contractTime(t, original["updatedAt"])
			var evidence []json.RawMessage
			if err := json.Unmarshal(original["evidence"], &evidence); err != nil || len(evidence) != 1 {
				t.Fatal("missing fixture evidence")
			}
			observation := contractObject(t, evidence[0], "deviceId", "destination", "protocol", "bytes", "connections", "observedAt")
			if string(observation["bytes"]) != "92000000" {
				t.Fatal("wrong fixture evidence")
			}
			contractTime(t, observation["observedAt"])

			// Historical observations endpoint contract verification
			var historical []json.RawMessage
			if err := json.Unmarshal(request("GET", "/api/observations?deviceId=laptop-a&start=2026-09-22T09:00:00Z&end=2026-09-22T10:00:00Z", "", 200), &historical); err != nil {
				t.Fatal(err)
			}
			if len(historical) != 1 {
				t.Fatalf("expected 1 historical observation, got %d", len(historical))
			}
			histObs := contractObject(t, historical[0], "deviceId", "destination", "protocol", "bytes", "connections", "observedAt")
			if string(histObs["bytes"]) != "92000000" {
				t.Fatal("wrong historical observation bytes")
			}
			contractTime(t, histObs["observedAt"])
			if string(request("GET", "/api/observations?deviceId=laptop-a&start=2026-09-22T09:00:00Z&end=2026-09-22T10:00:00Z&protocol=dns", "", 200)) != "[]\n" {
				t.Fatal("expected empty observations list for non-matching protocol")
			}

			// Device inventory endpoint contract verification
			var devices []json.RawMessage
			if err := json.Unmarshal(request("GET", "/api/devices", "", 200), &devices); err != nil {
				t.Fatal(err)
			}
			if len(devices) != 1 {
				t.Fatalf("expected 1 device in inventory, got %d", len(devices))
			}
			devObj := contractObject(t, devices[0], "id", "deviceId", "name", "ipAddress", "type", "status", "statusReason", "lastSeen", "totalBytes", "totalConnections", "openChangeCount")
			contractTime(t, devObj["lastSeen"])
			if string(devObj["status"]) != `"unknown"` {
				t.Fatal("historical records must not imply online")
			}
			if string(devObj["deviceId"]) != `"laptop-a"` {
				t.Fatalf("expected laptop-a deviceId, got %s", devObj["deviceId"])
			}
			if string(devObj["totalBytes"]) != "92000000" {
				t.Fatalf("expected 92000000 totalBytes, got %s", devObj["totalBytes"])
			}
			if string(devObj["totalConnections"]) != "320" {
				t.Fatalf("expected 320 totalConnections, got %s", devObj["totalConnections"])
			}
			if string(devObj["openChangeCount"]) != "1" {
				t.Fatalf("expected 1 openChangeCount, got %s", devObj["openChangeCount"])
			}

			baseline := contractObject(t, request("GET", "/api/baselines/laptop-a", "", 200), "deviceId", "learnedFrom", "learnedUntil", "builtAt", "measurementWindow", "normalDestinations", "normalVolume", "normalActivity", "normalConnections")
			for _, key := range []string{"learnedFrom", "learnedUntil", "builtAt"} {
				contractTime(t, baseline[key])
			}
			if string(baseline["measurementWindow"]) != `"1h0m0s"` {
				t.Fatal("wrong measurement interval")
			}
			volume := contractObject(t, baseline["normalVolume"], "min", "max")
			if string(volume["max"]) != "7000000" {
				t.Fatal("wrong trained baseline")
			}
			contractObject(t, baseline["normalConnections"], "min", "max")
			for _, status := range []string{"reviewing", "explained", "reviewing", "dismissed"} {
				updated := contractObject(t, request("PATCH", "/api/changes/"+id, `{"status":"`+status+`"}`, 200), "id", "deviceId", "summary", "evidence", "risk", "status", "createdAt", "updatedAt", "notes", "reviewedBy", "notesUpdatedAt", "detectedBaseline", "riskAssessment", "notificationStatus", "notifiedAt")
				if string(updated["status"]) != `"`+status+`"` {
					t.Fatal("wrong review state")
				}
				if !contractTime(t, updated["updatedAt"]).After(contractTime(t, original["updatedAt"])) {
					t.Fatal("audit timestamp did not advance")
				}
				for _, key := range []string{"id", "deviceId", "summary", "evidence", "risk", "createdAt"} {
					if !bytes.Equal(updated[key], original[key]) {
						t.Fatalf("review modified %s", key)
					}
				}
				got := contractObject(t, request("GET", "/api/changes/"+id, "", 200), "id", "deviceId", "summary", "evidence", "risk", "status", "createdAt", "updatedAt", "notes", "reviewedBy", "notesUpdatedAt", "detectedBaseline", "riskAssessment", "notificationStatus", "notifiedAt")
				if !bytes.Equal(got["status"], updated["status"]) || !bytes.Equal(got["updatedAt"], updated["updatedAt"]) {
					t.Fatal("read after write differs")
				}
				original = updated
			}
			if string(request("GET", "/api/changes?status=detected", "", 200)) != "[]\n" {
				t.Fatal("reviewed finding still detected")
			}
			if err := json.Unmarshal(request("GET", "/api/changes?status=dismissed", "", 200), &findings); err != nil || len(findings) != 1 {
				t.Fatal("updated status not filterable")
			}

			// After change is dismissed, openChangeCount for laptop-a must be 0
			var devicesAfterDismiss []json.RawMessage
			if err := json.Unmarshal(request("GET", "/api/devices", "", 200), &devicesAfterDismiss); err != nil {
				t.Fatal(err)
			}
			devAfter := contractObject(t, devicesAfterDismiss[0], "id", "deviceId", "name", "ipAddress", "type", "status", "statusReason", "lastSeen", "totalBytes", "totalConnections", "openChangeCount")
			if string(devAfter["openChangeCount"]) != "0" {
				t.Fatalf("expected 0 openChangeCount after dismissal, got %s", devAfter["openChangeCount"])
			}

			for _, tc := range []struct {
				method, path, body string
				status             int
			}{
				{"GET", "/api/changes/missing", "", 404},
				{"GET", "/api/baselines/missing", "", 404},
				{"GET", "/api/changes?risk=urgent", "", 400},
				{"GET", "/api/observations?start=2026-09-22T09:00:00Z&end=2026-09-22T10:00:00Z", "", 400},
				{"PATCH", "/api/changes/" + id, `{"status":"detected"}`, 400},
				{"POST", "/api/health", "{}", 405},
				{"POST", "/api/observations", "{}", 405},
				{"POST", "/api/devices", "{}", 405},
			} {
				contractObject(t, request(tc.method, tc.path, tc.body, tc.status), "error")
			}
			// Failed update must preserve the last successful review.
			got := contractObject(t, request("GET", "/api/changes/"+id, "", 200), "id", "deviceId", "summary", "evidence", "risk", "status", "createdAt", "updatedAt", "notes", "reviewedBy", "notesUpdatedAt", "detectedBaseline", "riskAssessment", "notificationStatus", "notifiedAt")
			if !bytes.Equal(got["updatedAt"], original["updatedAt"]) {
				t.Fatal("rejected update changed timestamp")
			}
		})
	}
}

func contractObject(t *testing.T, data []byte, keys ...string) map[string]json.RawMessage {
	t.Helper()
	var result map[string]json.RawMessage
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if len(result) != len(keys) {
		t.Fatalf("unexpected JSON shape: %s", data)
	}
	for _, key := range keys {
		if result[key] == nil {
			t.Fatalf("missing %s", key)
		}
	}
	return result
}

func contractTime(t *testing.T, data json.RawMessage) time.Time {
	t.Helper()
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		t.Fatal(err)
	}
	value, err := time.Parse(time.RFC3339Nano, text)
	if err != nil || !strings.HasSuffix(text, "Z") {
		t.Fatalf("invalid UTC timestamp %q", text)
	}
	return value
}

type waitingBaseline struct{ canceled chan struct{} }

func (b waitingBaseline) GetCurrent(ctx context.Context, _ string) (core.BaselineSnapshot, error) {
	<-ctx.Done()
	close(b.canceled)
	return core.BaselineSnapshot{}, ctx.Err()
}

func TestAPIIntegrationDeadlineCancellation(t *testing.T) {
	s, _ := httpapi.New(8080, 30*time.Millisecond, nil)
	reader := waitingBaseline{canceled: make(chan struct{})}
	s.RegisterBaselines(reader)
	server := httptest.NewServer(s.Handler())
	defer server.Close()
	client := server.Client()
	client.Timeout = 2 * time.Second
	response, err := client.Get(server.URL + "/api/baselines/device")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("timeout returned %d", response.StatusCode)
	}
	select {
	case <-reader.canceled:
	case <-time.After(time.Second):
		t.Fatal("deadline did not reach storage")
	}
}
