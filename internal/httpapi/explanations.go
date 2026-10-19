package httpapi

import (
	"context"
	"errors"
	"net/http"

	"project-sentinel/internal/core"
	"project-sentinel/internal/explain"
)

// RegisterExplanations reads a single finding without modifying stores. Provider
// requests occur only on this endpoint, never inside collection or detection.
func (s *Server) RegisterExplanations(changes core.ChangeReader, baselines core.BaselineReader, engine explain.Explainer) {
	s.Router.HandleFunc("/api/changes/{id}/explanation", func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}
		if err := r.Context().Err(); err != nil {
			writeJSON(w, 503, map[string]string{"error": "request canceled"})
			return
		}
		c, err := changes.Get(r.Context(), r.PathValue("id"))
		switch {
		case errors.Is(err, core.ErrChangeNotFound), errors.Is(err, core.ErrInvalidChangeID):
			writeJSON(w, 404, map[string]string{"error": "behavioral change not found"})
			return
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			writeJSON(w, 503, map[string]string{"error": "request canceled"})
			return
		case err != nil:
			writeJSON(w, 500, map[string]string{"error": "unable to retrieve behavioral change"})
			return
		}
		var baseline *core.BaselineSnapshot
		if c.DetectedBaseline != nil {
			baseline = c.DetectedBaseline
		} else if baselines != nil {
			snapshot, err := baselines.GetCurrent(r.Context(), c.DeviceID)
			switch {
			case err == nil:
				if snapshot.DeviceID != c.DeviceID || snapshot.Validate() != nil {
					writeJSON(w, 500, map[string]string{"error": "invalid baseline context"})
					return
				}
				baseline = &snapshot
			case errors.Is(err, core.ErrBaselineNotFound): // New devices need no baseline.
			case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
				writeJSON(w, 503, map[string]string{"error": "request canceled"})
				return
			default:
				writeJSON(w, 500, map[string]string{"error": "unable to retrieve baseline context"})
				return
			}
		}
		result, err := engine.Explain(r.Context(), c, baseline)
		switch {
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			writeJSON(w, 503, map[string]string{"error": "request canceled"})
		case err != nil:
			writeJSON(w, 500, map[string]string{"error": "unable to explain finding"})
		default:
			writeJSON(w, 200, result)
		}
	})
}
