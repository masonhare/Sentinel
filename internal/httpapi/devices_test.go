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

type mockDeviceReader struct {
	listFn func(ctx context.Context) ([]core.DeviceTraffic, error)
}

type capturedIdentity struct{ macs []string }

func (m capturedIdentity) DeviceIdentity(ip string) (string, []string, string) {
	if ip == "192.168.1.55" {
		return "phone.local", m.macs, "multicast-dns"
	}
	return "", nil, ""
}

func TestDevicesExposeObservedIdentityWithoutChangingID(t *testing.T) {
	reader := &mockDeviceReader{listFn: func(context.Context) ([]core.DeviceTraffic, error) {
		return []core.DeviceTraffic{{DeviceID: "192.168.1.55"}, {DeviceID: "192.168.1.56"}}, nil
	}}
	for _, macs := range [][]string{{"02:03:04:05:06:07"}, {"02:03:04:05:06:07", "02:03:04:05:06:08"}} {
		rec := httptest.NewRecorder()
		httpapi.DevicesHandler(reader, nil, capturedIdentity{macs})(rec, httptest.NewRequest("GET", "/api/devices", nil))
		var result []httpapi.DeviceResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if len(result) != 2 || result[0].ID != "192.168.1.55" || result[0].Name != "phone.local" || result[0].NameSource != "multicast-dns" || len(result[0].MACAddresses) != len(macs) {
			t.Fatalf("wrong identity response: %+v", result)
		}
		if len(macs) > 1 && result[0].MAC != "" {
			t.Fatal("ambiguous MAC presented as definitive")
		}
		if result[1].Name != "192.168.1.56" || result[1].MAC != "" {
			t.Fatal("unknown identity fabricated")
		}
	}
}

func (m *mockDeviceReader) ListDevices(ctx context.Context) ([]core.DeviceTraffic, error) {
	if m.listFn != nil {
		return m.listFn(ctx)
	}
	return nil, nil
}

type mockChangeReader struct {
	listFn func(ctx context.Context) ([]core.BehavioralChange, error)
	getFn  func(ctx context.Context, id string) (core.BehavioralChange, error)
}

func (m *mockChangeReader) List(ctx context.Context) ([]core.BehavioralChange, error) {
	if m.listFn != nil {
		return m.listFn(ctx)
	}
	return nil, nil
}

func (m *mockChangeReader) Get(ctx context.Context, id string) (core.BehavioralChange, error) {
	if m.getFn != nil {
		return m.getFn(ctx, id)
	}
	return core.BehavioralChange{}, store.ErrChangeNotFound
}

func TestDevicesHandler_Empty(t *testing.T) {
	reader := &mockDeviceReader{
		listFn: func(ctx context.Context) ([]core.DeviceTraffic, error) {
			return []core.DeviceTraffic{}, nil
		},
	}
	chReader := &mockChangeReader{
		listFn: func(ctx context.Context) ([]core.BehavioralChange, error) {
			return nil, nil
		},
	}

	handler := httpapi.DevicesHandler(reader, chReader)
	req := httptest.NewRequest(http.MethodGet, "/api/devices", nil)
	rec := httptest.NewRecorder()

	handler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("expected Content-Type application/json, got %q", rec.Header().Get("Content-Type"))
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected Cache-Control no-store, got %q", rec.Header().Get("Cache-Control"))
	}

	var devices []httpapi.DeviceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &devices); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if devices == nil || len(devices) != 0 {
		t.Fatalf("expected empty slice, got %+v", devices)
	}
	if rec.Body.String() != "[]\n" && rec.Body.String() != "[]" {
		t.Fatalf("expected exact JSON [], got %q", rec.Body.String())
	}
}

func TestDevicesHandler_Populated(t *testing.T) {
	t1 := time.Date(2026, 9, 20, 21, 15, 0, 0, time.UTC)
	t2 := time.Date(2026, 9, 20, 21, 30, 0, 0, time.UTC)

	reader := &mockDeviceReader{
		listFn: func(ctx context.Context) ([]core.DeviceTraffic, error) {
			return []core.DeviceTraffic{
				{
					DeviceID:         "camera-front",
					LastSeen:         t1,
					TotalBytes:       5000000,
					TotalConnections: 20,
				},
				{
					DeviceID:         "laptop-a",
					LastSeen:         t2,
					TotalBytes:       12000000,
					TotalConnections: 85,
				},
			}, nil
		},
	}

	now := time.Date(2026, 9, 20, 21, 35, 0, 0, time.UTC)
	dummyObs := []core.Observation{
		{
			DeviceID:    "laptop-a",
			Destination: "example.com",
			Protocol:    "https",
			Bytes:       100,
			Connections: 1,
			ObservedAt:  t1,
		},
	}

	ch1, _ := core.NewBehavioralChange("ch-1", "laptop-a", "spike", core.RiskHigh, dummyObs, now)
	ch1.Status = core.StatusDetected

	ch2, _ := core.NewBehavioralChange("ch-2", "laptop-a", "reviewing spike", core.RiskMedium, dummyObs, now)
	ch2.Status = core.StatusReviewing

	ch3, _ := core.NewBehavioralChange("ch-3", "laptop-a", "explained spike", core.RiskLow, dummyObs, now)
	ch3.Status = core.StatusExplained

	ch4, _ := core.NewBehavioralChange("ch-4", "laptop-a", "dismissed spike", core.RiskLow, dummyObs, now)
	ch4.Status = core.StatusDismissed

	ch5, _ := core.NewBehavioralChange("ch-5", "camera-front", "camera anomaly", core.RiskCritical, dummyObs, now)
	ch5.Status = core.StatusDetected

	chReader := &mockChangeReader{
		listFn: func(ctx context.Context) ([]core.BehavioralChange, error) {
			return []core.BehavioralChange{ch1, ch2, ch3, ch4, ch5}, nil
		},
	}

	handler := httpapi.DevicesHandler(reader, chReader)
	req := httptest.NewRequest(http.MethodGet, "/api/devices", nil)
	rec := httptest.NewRecorder()

	handler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var devices []httpapi.DeviceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &devices); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(devices) != 2 {
		t.Fatalf("expected 2 devices, got %d", len(devices))
	}

	// First device: camera-front
	cam := devices[0]
	if cam.ID != "camera-front" || cam.DeviceID != "camera-front" {
		t.Errorf("expected id camera-front, got %s / %s", cam.ID, cam.DeviceID)
	}
	if cam.Name != "camera-front" || cam.IPAddress != "camera-front" {
		t.Errorf("expected name/ipAddress camera-front, got %s / %s", cam.Name, cam.IPAddress)
	}
	if cam.Type != "Device" || cam.Status != "unknown" {
		t.Errorf("expected type Device and status online, got %s / %s", cam.Type, cam.Status)
	}
	if !cam.LastSeen.Equal(t1) {
		t.Errorf("expected lastSeen %v, got %v", t1, cam.LastSeen)
	}
	if cam.TotalBytes != 5000000 || cam.TotalConnections != 20 {
		t.Errorf("unexpected traffic totals: bytes=%d, conns=%d", cam.TotalBytes, cam.TotalConnections)
	}
	if cam.OpenChangeCount != 1 {
		t.Errorf("expected openChangeCount 1 for camera-front, got %d", cam.OpenChangeCount)
	}

	// Second device: laptop-a (has 1 detected + 1 reviewing = 2 open changes)
	lap := devices[1]
	if lap.ID != "laptop-a" || lap.DeviceID != "laptop-a" {
		t.Errorf("expected id laptop-a, got %s / %s", lap.ID, lap.DeviceID)
	}
	if lap.TotalBytes != 12000000 || lap.TotalConnections != 85 {
		t.Errorf("unexpected traffic totals: bytes=%d, conns=%d", lap.TotalBytes, lap.TotalConnections)
	}
	if lap.OpenChangeCount != 2 {
		t.Errorf("expected openChangeCount 2 for laptop-a, got %d", lap.OpenChangeCount)
	}
}

func TestDevicesHandler_NilChangeReader(t *testing.T) {
	reader := &mockDeviceReader{
		listFn: func(ctx context.Context) ([]core.DeviceTraffic, error) {
			return []core.DeviceTraffic{
				{
					DeviceID:         "device-1",
					LastSeen:         time.Now().UTC(),
					TotalBytes:       100,
					TotalConnections: 2,
				},
			}, nil
		},
	}

	handler := httpapi.DevicesHandler(reader, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/devices", nil)
	rec := httptest.NewRecorder()

	handler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	var devices []httpapi.DeviceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &devices); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if len(devices) != 1 || devices[0].OpenChangeCount != 0 {
		t.Fatalf("expected 1 device with 0 open changes, got %+v", devices)
	}
}

func TestDevicesHandler_Methods(t *testing.T) {
	reader := &mockDeviceReader{}
	handler := httpapi.DevicesHandler(reader, nil)

	// GET and HEAD allowed
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		req := httptest.NewRequest(method, "/api/devices", nil)
		rec := httptest.NewRecorder()
		handler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("method %s: expected 200, got %d", method, rec.Code)
		}
	}

	// POST, PUT, DELETE, PATCH rejected with 405 and Allow header
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		req := httptest.NewRequest(method, "/api/devices", nil)
		rec := httptest.NewRecorder()
		handler(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("method %s: expected 405, got %d", method, rec.Code)
		}
		if rec.Header().Get("Allow") != "GET, HEAD" {
			t.Fatalf("method %s: expected Allow 'GET, HEAD', got %q", method, rec.Header().Get("Allow"))
		}
	}
}

func TestDevicesHandler_ContextCancellation(t *testing.T) {
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	reader := &mockDeviceReader{
		listFn: func(ctx context.Context) ([]core.DeviceTraffic, error) {
			return nil, ctx.Err()
		},
	}
	handler := httpapi.DevicesHandler(reader, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/devices", nil).WithContext(canceledCtx)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503, got %d", rec.Code)
	}

	// Also test reader returning context.Canceled error directly
	reader2 := &mockDeviceReader{
		listFn: func(ctx context.Context) ([]core.DeviceTraffic, error) {
			return nil, context.Canceled
		},
	}
	handler2 := httpapi.DevicesHandler(reader2, nil)
	req2 := httptest.NewRequest(http.MethodGet, "/api/devices", nil)
	rec2 := httptest.NewRecorder()
	handler2(rec2, req2)
	if rec2.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503 when reader returns context.Canceled, got %d", rec2.Code)
	}
}

func TestDevicesHandler_StoreErrors(t *testing.T) {
	// Nil device reader returns 500
	handlerNil := httpapi.DevicesHandler(nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/devices", nil)
	rec := httptest.NewRecorder()
	handlerNil(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500 for nil reader, got %d", rec.Code)
	}

	// Unexpected reader error returns 500
	readerErr := &mockDeviceReader{
		listFn: func(ctx context.Context) ([]core.DeviceTraffic, error) {
			return nil, errors.New("database disk corruption")
		},
	}
	handlerErr := httpapi.DevicesHandler(readerErr, nil)
	req = httptest.NewRequest(http.MethodGet, "/api/devices", nil)
	rec = httptest.NewRecorder()
	handlerErr(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500 for reader error, got %d", rec.Code)
	}
	var errResp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatal(err)
	}
	if errResp["error"] != "unable to retrieve devices" {
		t.Fatalf("expected sanitized error message, got %q", errResp["error"])
	}
}

func TestDevicesHandler_WithRealStores(t *testing.T) {
	t.Run("memory", func(t *testing.T) {
		obsStore := store.NewObservationMemoryStore()
		chStore := store.NewChangeMemoryStore()

		start := time.Date(2026, 9, 21, 10, 0, 0, 0, time.UTC)
		obs := []core.Observation{
			{
				DeviceID:    "printer-1",
				Destination: "print.local",
				Protocol:    "ipp",
				Bytes:       5000,
				Connections: 3,
				ObservedAt:  start,
			},
		}
		if err := obsStore.SaveObservations(context.Background(), obs); err != nil {
			t.Fatal(err)
		}
		change, _ := core.NewBehavioralChange("c1", "printer-1", "unusual print", core.RiskLow, obs, start)
		if err := chStore.Save(context.Background(), change); err != nil {
			t.Fatal(err)
		}

		handler := httpapi.DevicesHandler(obsStore, chStore)
		req := httptest.NewRequest(http.MethodGet, "/api/devices", nil)
		rec := httptest.NewRecorder()
		handler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var devices []httpapi.DeviceResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &devices); err != nil {
			t.Fatal(err)
		}
		if len(devices) != 1 {
			t.Fatalf("expected 1 device, got %d", len(devices))
		}
		if devices[0].DeviceID != "printer-1" || devices[0].OpenChangeCount != 1 {
			t.Fatalf("unexpected device: %+v", devices[0])
		}
	})

	t.Run("sqlite", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "devices_test.db")
		obsStore, err := store.OpenSQLiteObservationStore(context.Background(), dbPath)
		if err != nil {
			t.Fatal(err)
		}
		defer obsStore.Close()
		chStore, err := store.OpenSQLiteChangeStore(context.Background(), dbPath)
		if err != nil {
			t.Fatal(err)
		}
		defer chStore.Close()

		start := time.Date(2026, 9, 21, 10, 0, 0, 0, time.UTC)
		obs := []core.Observation{
			{
				DeviceID:    "server-1",
				Destination: "dns.local",
				Protocol:    "dns",
				Bytes:       1024,
				Connections: 8,
				ObservedAt:  start,
			},
		}
		if err := obsStore.SaveObservations(context.Background(), obs); err != nil {
			t.Fatal(err)
		}

		handler := httpapi.DevicesHandler(obsStore, chStore)
		req := httptest.NewRequest(http.MethodGet, "/api/devices", nil)
		rec := httptest.NewRecorder()
		handler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var devices []httpapi.DeviceResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &devices); err != nil {
			t.Fatal(err)
		}
		if len(devices) != 1 {
			t.Fatalf("expected 1 device, got %d", len(devices))
		}
		if devices[0].DeviceID != "server-1" || devices[0].OpenChangeCount != 0 {
			t.Fatalf("unexpected device: %+v", devices[0])
		}
	})
}

func TestDevicesHandler_ExcludesExternalIPs(t *testing.T) {
	storeMem := store.NewObservationMemoryStore()
	now := time.Date(2026, 9, 21, 10, 0, 0, 0, time.UTC)
	obs := []core.Observation{
		{DeviceID: "192.168.1.50", Destination: "1.1.1.1", Protocol: "dns", Bytes: 100, Connections: 1, ObservedAt: now},
		{DeviceID: "8.8.8.8", Destination: "1.1.1.1", Protocol: "dns", Bytes: 100, Connections: 1, ObservedAt: now},
		{DeviceID: "laptop-a", Destination: "1.1.1.1", Protocol: "dns", Bytes: 100, Connections: 1, ObservedAt: now},
	}
	if err := storeMem.SaveObservations(context.Background(), obs); err != nil {
		t.Fatal(err)
	}

	handler := httpapi.DevicesHandler(storeMem, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/devices", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var devices []httpapi.DeviceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &devices); err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Fatalf("expected 2 devices (excluding 8.8.8.8), got %d: %+v", len(devices), devices)
	}
	for _, d := range devices {
		if d.DeviceID == "8.8.8.8" {
			t.Fatalf("public IP should not be listed as a device")
		}
	}
}
