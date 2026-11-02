package httpapi

import (
	"context"
	"net/http"

	"project-sentinel/internal/alert"
)

// AlertTester dispatches test notifications.
type AlertTester interface {
	SendTestAlert(ctx context.Context) (alert.TestAlertResult, error)
}

type testAlertResponse struct {
	Success bool   `json:"success"`
	Sinks   int    `json:"sinks"`
	Message string `json:"message"`
	Error   string `json:"error,omitempty"`
}

// RegisterAlerts registers the test alert endpoint.
func (s *Server) RegisterAlerts(tester AlertTester) {
	s.Router.HandleFunc("/api/alerts/test", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		if tester == nil {
			writeJSON(w, http.StatusServiceUnavailable, testAlertResponse{
				Success: false,
				Message: "alert dispatcher not configured",
				Error:   "alert dispatcher not configured",
			})
			return
		}
		result, err := tester.SendTestAlert(r.Context())
		resp := testAlertResponse{
			Success: result.Success,
			Sinks:   result.Sinks,
			Message: result.Message,
			Error:   result.Error,
		}
		if err != nil {
			if result.Sinks == 0 {
				writeJSON(w, http.StatusBadRequest, resp)
				return
			}
			writeJSON(w, http.StatusBadGateway, resp)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	})
}
