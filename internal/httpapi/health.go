package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"project-sentinel/internal/health"
)

// Readiness provides the service health response.
type Readiness interface {
	Health(context.Context) health.Report
}

type healthResponse struct {
	Service     string    `json:"service"`
	Environment string    `json:"environment"`
	Ready       bool      `json:"ready"`
	Message     string    `json:"message"`
	Checked     time.Time `json:"checked"`
}

// RegisterHealth registers readiness using the request context. Environment is
// included alongside the four fields required by the frontend contract.
func (s *Server) RegisterHealth(checker Readiness, environment string) {
	s.Router.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusMethodNotAllowed)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "method not allowed"})
			return
		}
		report := checker.Health(r.Context())
		status := http.StatusOK
		if !report.Ready {
			status = http.StatusServiceUnavailable
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(healthResponse{
			Service: report.Service, Environment: environment, Ready: report.Ready,
			Message: report.Message, Checked: report.Checked.UTC(),
		})
	})
}
