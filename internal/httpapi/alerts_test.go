package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"project-sentinel/internal/alert"
	"project-sentinel/internal/httpapi"
)

type mockAlertTester struct {
	result alert.TestAlertResult
	err    error
}

func (m *mockAlertTester) SendTestAlert(ctx context.Context) (alert.TestAlertResult, error) {
	return m.result, m.err
}

func TestAlertsEndpoint(t *testing.T) {
	s, err := httpapi.New(8080, time.Second, nil)
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}

	t.Run("wrong method", func(t *testing.T) {
		s.RegisterAlerts(&mockAlertTester{})
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/alerts/test", nil))
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("expected 405 Method Not Allowed, got %d", w.Code)
		}
	})

	t.Run("nil tester", func(t *testing.T) {
		sNil, _ := httpapi.New(8080, time.Second, nil)
		sNil.RegisterAlerts(nil)
		w := httptest.NewRecorder()
		sNil.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/api/alerts/test", nil))
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("expected 503 Service Unavailable, got %d", w.Code)
		}
	})

	t.Run("no sinks configured", func(t *testing.T) {
		tester := &mockAlertTester{
			result: alert.TestAlertResult{
				Success: false,
				Sinks:   0,
				Message: "no alert sinks configured",
				Error:   "no alert sinks configured",
			},
			err: errors.New("no alert sinks configured"),
		}
		sNoSinks, _ := httpapi.New(8080, time.Second, nil)
		sNoSinks.RegisterAlerts(tester)

		w := httptest.NewRecorder()
		sNoSinks.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/api/alerts/test", nil))
		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400 Bad Request, got %d", w.Code)
		}
		var resp map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("invalid json: %v", err)
		}
		if resp["success"] != false || resp["sinks"] != float64(0) {
			t.Errorf("unexpected body: %+v", resp)
		}
	})

	t.Run("sink failure", func(t *testing.T) {
		tester := &mockAlertTester{
			result: alert.TestAlertResult{
				Success: false,
				Sinks:   1,
				Message: "failed to dispatch test alert: connection refused",
				Error:   "connection refused",
			},
			err: errors.New("connection refused"),
		}
		sFail, _ := httpapi.New(8080, time.Second, nil)
		sFail.RegisterAlerts(tester)

		w := httptest.NewRecorder()
		sFail.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/api/alerts/test", nil))
		if w.Code != http.StatusBadGateway {
			t.Errorf("expected 502 Bad Gateway, got %d", w.Code)
		}
		var resp map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("invalid json: %v", err)
		}
		if resp["success"] != false || resp["sinks"] != float64(1) {
			t.Errorf("unexpected body: %+v", resp)
		}
	})

	t.Run("success", func(t *testing.T) {
		tester := &mockAlertTester{
			result: alert.TestAlertResult{
				Success: true,
				Sinks:   2,
				Message: "test alert sent to 2 sink(s)",
			},
			err: nil,
		}
		sOK, _ := httpapi.New(8080, time.Second, nil)
		sOK.RegisterAlerts(tester)

		w := httptest.NewRecorder()
		sOK.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/api/alerts/test", nil))
		if w.Code != http.StatusOK {
			t.Errorf("expected 200 OK, got %d", w.Code)
		}
		var resp map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("invalid json: %v", err)
		}
		if resp["success"] != true || resp["sinks"] != float64(2) {
			t.Errorf("unexpected body: %+v", resp)
		}
	})
}
