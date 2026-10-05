package httpapi

import (
	"context"
	"errors"
	"net/http"

	"project-sentinel/internal/evaluate"
)

// RegisterEvaluation exposes the existing controlled fixture report. Each
// request evaluates isolated fixtures without changing application stores.
func (s *Server) RegisterEvaluation() {
	s.registerEvaluation(evaluate.Run)
}

func (s *Server) registerEvaluation(run func(context.Context) (evaluate.Report, error)) {
	s.Router.HandleFunc("/api/evaluation", func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}
		report, err := run(r.Context())
		switch {
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "request canceled"})
		case err != nil:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unable to evaluate fixtures"})
		default:
			// Scoring mismatches are report data, not an HTTP execution failure.
			writeJSON(w, http.StatusOK, report)
		}
	})
}
