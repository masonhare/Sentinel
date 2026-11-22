package httpapi

import (
	"context"
	"net/http"
	"project-sentinel/internal/health"
)

// DiagnosticsReader provides operational diagnostics to the HTTP API.
type DiagnosticsReader interface {
	Diagnostics(context.Context) (health.Diagnostics, error)
}

// RegisterDiagnostics adds the operational diagnostics endpoint.
func (s *Server) RegisterDiagnostics(reader DiagnosticsReader) {
	s.Router.HandleFunc("/api/health/diagnostics", func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}
		if reader == nil {
			writeJSON(w, 503, map[string]string{"error": "diagnostics unavailable"})
			return
		}
		data, err := reader.Diagnostics(r.Context())
		if err != nil {
			writeJSON(w, 503, map[string]string{"error": "diagnostics request canceled or unavailable"})
			return
		}
		writeJSON(w, 200, data)
	})
}
