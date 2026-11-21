package httpapi

import (
	"net/http"
	"project-sentinel/internal/report"
)

// RegisterDigest adds digest schedule and delivery-status endpoints.
func (s *Server) RegisterDigest(d *report.Digest) {
	s.Router.HandleFunc("/api/reports/digest", func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}
		status, err := d.Status(r.Context())
		if err != nil {
			writeJSON(w, 503, map[string]string{"error": "digest status unavailable"})
			return
		}
		writeJSON(w, 200, status)
	})
}
