package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/httpapi"
	"project-sentinel/internal/store"
)

type mockObservationReader struct {
	listFn func(ctx context.Context, deviceID string, start, end time.Time) ([]core.Observation, error)
}

func (m *mockObservationReader) ListObservations(ctx context.Context, deviceID string, start, end time.Time) ([]core.Observation, error) {
	if m.listFn != nil {
		return m.listFn(ctx, deviceID, start, end)
	}
	return nil, nil
}

func sampleTestObservations() []core.Observation {
	t1 := time.Date(2026, 9, 20, 21, 10, 0, 0, time.UTC)
	t2 := time.Date(2026, 9, 20, 21, 25, 0, 0, time.UTC)
	t3 := time.Date(2026, 9, 20, 21, 40, 0, 0, time.UTC)

	return []core.Observation{
		{
			DeviceID:    "device-001",
			Destination: "example.com",
			Protocol:    "HTTPS",
			Bytes:       4500000,
			Connections: 25,
			ObservedAt:  t1,
		},
		{
			DeviceID:    "device-001",
			Destination: "dns.quad9.net",
			Protocol:    "DNS",
			Bytes:       1024,
			Connections: 4,
			ObservedAt:  t2,
		},
		{
			DeviceID:    "device-002",
			Destination: "updates.vendor.com",
			Protocol:    "HTTPS",
			Bytes:       120000,
			Connections: 2,
			ObservedAt:  t3,
		},
	}
}

func TestObservationsHandler_Success(t *testing.T) {
	memStore := store.NewObservationMemoryStore()
	ctx := context.Background()
	if err := memStore.SaveObservations(ctx, sampleTestObservations()); err != nil {
		t.Fatalf("failed to seed observations: %v", err)
	}

	handler := httpapi.ObservationsHandler(memStore)

	req := httptest.NewRequest(http.MethodGet, "/api/observations?deviceId=device-001&start=2026-09-20T21:00:00Z&end=2026-09-20T22:00:00Z", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	contentType := rec.Header().Get("Content-Type")
	if contentType != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", contentType)
	}
	cacheControl := rec.Header().Get("Cache-Control")
	if cacheControl != "no-store" {
		t.Errorf("expected Cache-Control no-store, got %q", cacheControl)
	}

	// Verify camelCase JSON keys match docs/frontend-api-contracts.md
	var rawList []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rawList); err != nil {
		t.Fatalf("failed to unmarshal into generic map: %v", err)
	}

	if len(rawList) != 2 {
		t.Fatalf("expected 2 observations for device-001, got %d", len(rawList))
	}

	expectedKeys := []string{"deviceId", "destination", "protocol", "bytes", "connections", "observedAt"}
	for _, key := range expectedKeys {
		if _, ok := rawList[0][key]; !ok {
			t.Errorf("expected JSON key %q in response, but missing from: %+v", key, rawList[0])
		}
	}

	if rawList[0]["deviceId"] != "device-001" || rawList[0]["destination"] != "example.com" {
		t.Errorf("unexpected first observation: %+v", rawList[0])
	}
	if rawList[1]["deviceId"] != "device-001" || rawList[1]["protocol"] != "DNS" {
		t.Errorf("unexpected second observation: %+v", rawList[1])
	}
}

func TestObservationsHandler_AlternativeDeviceIDParam(t *testing.T) {
	memStore := store.NewObservationMemoryStore()
	ctx := context.Background()
	if err := memStore.SaveObservations(ctx, sampleTestObservations()); err != nil {
		t.Fatalf("failed to seed observations: %v", err)
	}

	handler := httpapi.ObservationsHandler(memStore)

	// Test device_id snake_case parameter fallback
	req := httptest.NewRequest(http.MethodGet, "/api/observations?device_id=device-002&start=2026-09-20T21:00:00Z&end=2026-09-20T22:00:00Z", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var rawList []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rawList); err != nil {
		t.Fatalf("failed to decode response JSON: %v", err)
	}

	if len(rawList) != 1 {
		t.Fatalf("expected 1 observation for device-002, got %d", len(rawList))
	}
	if rawList[0]["deviceId"] != "device-002" {
		t.Errorf("expected device-002, got %v", rawList[0]["deviceId"])
	}
}

func TestObservationsHandler_ProtocolFilter(t *testing.T) {
	memStore := store.NewObservationMemoryStore()
	ctx := context.Background()
	if err := memStore.SaveObservations(ctx, sampleTestObservations()); err != nil {
		t.Fatalf("failed to seed observations: %v", err)
	}

	handler := httpapi.ObservationsHandler(memStore)

	// Filter by lowercase "https"
	req := httptest.NewRequest(http.MethodGet, "/api/observations?deviceId=device-001&start=2026-09-20T21:00:00Z&end=2026-09-20T22:00:00Z&protocol=https", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var results []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &results); err != nil {
		t.Fatalf("failed to decode response JSON: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 HTTPS observation, got %d", len(results))
	}
	if results[0]["protocol"] != "HTTPS" {
		t.Errorf("expected HTTPS, got %v", results[0]["protocol"])
	}

	// Filter by non-existent protocol
	req2 := httptest.NewRequest(http.MethodGet, "/api/observations?deviceId=device-001&start=2026-09-20T21:00:00Z&end=2026-09-20T22:00:00Z&protocol=SSH", nil)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec2.Code, rec2.Body.String())
	}
	if rec2.Body.String() != "[]\n" {
		t.Errorf("expected response to be exact empty JSON array '[]\\n', got %q", rec2.Body.String())
	}
}

func TestObservationsHandler_EmptyResults(t *testing.T) {
	memStore := store.NewObservationMemoryStore()
	handler := httpapi.ObservationsHandler(memStore)

	req := httptest.NewRequest(http.MethodGet, "/api/observations?deviceId=unknown-device&start=2026-09-20T21:00:00Z&end=2026-09-20T22:00:00Z", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "[]\n" {
		t.Errorf("expected response to be '[]\\n', got %q", rec.Body.String())
	}
}

func TestObservationsHandler_ValidationErrors(t *testing.T) {
	memStore := store.NewObservationMemoryStore()
	handler := httpapi.ObservationsHandler(memStore)

	tests := []struct {
		name       string
		query      string
		wantStatus int
		wantSubstr string
	}{
		{
			name:       "missing deviceId",
			query:      "?start=2026-09-20T21:00:00Z&end=2026-09-20T22:00:00Z",
			wantStatus: http.StatusBadRequest,
			wantSubstr: "deviceId is required",
		},
		{
			name:       "whitespace deviceId",
			query:      "?deviceId=%20%20&start=2026-09-20T21:00:00Z&end=2026-09-20T22:00:00Z",
			wantStatus: http.StatusBadRequest,
			wantSubstr: "deviceId is required",
		},
		{
			name:       "missing start",
			query:      "?deviceId=dev-1&end=2026-09-20T22:00:00Z",
			wantStatus: http.StatusBadRequest,
			wantSubstr: "start timestamp is required",
		},
		{
			name:       "invalid start format",
			query:      "?deviceId=dev-1&start=not-a-date&end=2026-09-20T22:00:00Z",
			wantStatus: http.StatusBadRequest,
			wantSubstr: "invalid start timestamp",
		},
		{
			name:       "missing end",
			query:      "?deviceId=dev-1&start=2026-09-20T21:00:00Z",
			wantStatus: http.StatusBadRequest,
			wantSubstr: "end timestamp is required",
		},
		{
			name:       "invalid end format",
			query:      "?deviceId=dev-1&start=2026-09-20T21:00:00Z&end=bad-end",
			wantStatus: http.StatusBadRequest,
			wantSubstr: "invalid end timestamp",
		},
		{
			name:       "end before start",
			query:      "?deviceId=dev-1&start=2026-09-20T22:00:00Z&end=2026-09-20T21:00:00Z",
			wantStatus: http.StatusBadRequest,
			wantSubstr: "invalid observation window",
		},
		{
			name:       "end equals start",
			query:      "?deviceId=dev-1&start=2026-09-20T21:00:00Z&end=2026-09-20T21:00:00Z",
			wantStatus: http.StatusBadRequest,
			wantSubstr: "invalid observation window",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/observations"+tt.query, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d: %s", tt.wantStatus, rec.Code, rec.Body.String())
			}

			var errResp map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
				t.Fatalf("expected JSON error response, got error unmarshaling: %v", err)
			}
			msg := errResp["error"]
			if msg == "" {
				t.Fatalf("expected non-empty error property in response: %s", rec.Body.String())
			}
		})
	}
}

func TestObservationsHandler_MethodNotAllowed(t *testing.T) {
	memStore := store.NewObservationMemoryStore()
	handler := httpapi.ObservationsHandler(memStore)

	disallowedMethods := []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}
	for _, method := range disallowedMethods {
		t.Run(method, func(t *testing.T) {
			req := httptest.NewRequest(method, "/api/observations", nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("expected 405 Method Not Allowed, got %d", rec.Code)
			}
			if rec.Header().Get("Allow") != "GET, HEAD" {
				t.Errorf("expected Allow header 'GET, HEAD', got %q", rec.Header().Get("Allow"))
			}

			var errResp map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
				t.Errorf("expected JSON error response: %v", err)
			}
		})
	}
}

func TestObservationsHandler_HeadMethod(t *testing.T) {
	memStore := store.NewObservationMemoryStore()
	handler := httpapi.ObservationsHandler(memStore)

	req := httptest.NewRequest(http.MethodHead, "/api/observations?deviceId=dev-1&start=2026-09-20T21:00:00Z&end=2026-09-20T22:00:00Z", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 OK for HEAD request, got %d", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", rec.Header().Get("Content-Type"))
	}
}

func TestObservationsHandler_InternalError(t *testing.T) {
	failingReader := &mockObservationReader{
		listFn: func(ctx context.Context, deviceID string, start, end time.Time) ([]core.Observation, error) {
			return nil, errors.New("disk failure")
		},
	}

	handler := httpapi.ObservationsHandler(failingReader)
	req := httptest.NewRequest(http.MethodGet, "/api/observations?deviceId=dev-1&start=2026-09-20T21:00:00Z&end=2026-09-20T22:00:00Z", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 Internal Server Error, got %d: %s", rec.Code, rec.Body.String())
	}

	var errResp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("expected JSON error response: %v", err)
	}
	if errResp["error"] != "unable to retrieve observations" {
		t.Errorf("expected generic error message, got %q", errResp["error"])
	}
}

func TestObservationsHandler_Cancellation(t *testing.T) {
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	memStore := store.NewObservationMemoryStore()
	handler := httpapi.ObservationsHandler(memStore)

	req := httptest.NewRequest(http.MethodGet, "/api/observations?deviceId=dev-1&start=2026-09-20T21:00:00Z&end=2026-09-20T22:00:00Z", nil).WithContext(canceledCtx)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 Service Unavailable, got %d", rec.Code)
	}

	var errResp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("expected JSON error response: %v", err)
	}
	if errResp["error"] != "request canceled" {
		t.Errorf("expected 'request canceled', got %q", errResp["error"])
	}
}

func TestServer_RegisterObservations_IntegrationWithSQLite(t *testing.T) {
	ctx := context.Background()
	dbDir := t.TempDir()
	dbPath := filepath.Join(dbDir, "test-api.db")

	sqliteStore, err := store.OpenSQLiteObservationStore(ctx, dbPath)
	if err != nil {
		t.Fatalf("failed to open sqlite store: %v", err)
	}
	defer sqliteStore.Close()

	if err := sqliteStore.SaveObservations(ctx, sampleTestObservations()); err != nil {
		t.Fatalf("failed to seed sqlite: %v", err)
	}

	server, err := httpapi.New(8080, 5*time.Second, nil)
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	server.RegisterObservations(sqliteStore)

	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/observations?deviceId=device-001&start=2026-09-20T21:00:00Z&end=2026-09-20T22:00:00Z")
	if err != nil {
		t.Fatalf("HTTP request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	var results []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(results) != 2 {
		t.Errorf("expected 2 observations, got %d", len(results))
	}
}
