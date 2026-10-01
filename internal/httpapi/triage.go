package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
)

type ChangeReviewer interface {
	UpdateStatus(context.Context, string, core.ChangeStatus, time.Time) (core.BehavioralChange, error)
}

// RegisterTriage adds status updates alongside RegisterChanges' read routes.
func (s *Server) RegisterTriage(reviewer ChangeReviewer) {
	s.Router.HandleFunc("PATCH /api/changes/{id}", func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			writeJSON(w, 415, map[string]string{"error": "Content-Type must be application/json"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var payload struct {
			Status core.ChangeStatus `json:"status"`
		}
		if err := decoder.Decode(&payload); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				writeJSON(w, 413, map[string]string{"error": "request body too large"})
				return
			}
			writeJSON(w, 400, map[string]string{"error": "body must contain only a status field"})
			return
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			writeJSON(w, 400, map[string]string{"error": "body must be one JSON object"})
			return
		}
		if payload.Status != core.StatusReviewing && payload.Status != core.StatusExplained && payload.Status != core.StatusDismissed {
			writeJSON(w, 400, map[string]string{"error": store.ErrInvalidReviewStatus.Error()})
			return
		}
		change, err := reviewer.UpdateStatus(r.Context(), r.PathValue("id"), payload.Status, time.Now().UTC())
		switch {
		case errors.Is(err, store.ErrChangeNotFound):
			writeJSON(w, 404, map[string]string{"error": "behavioral change not found"})
		case errors.Is(err, store.ErrInvalidReviewStatus):
			writeJSON(w, 400, map[string]string{"error": store.ErrInvalidReviewStatus.Error()})
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			writeJSON(w, 503, map[string]string{"error": "request canceled"})
		case err != nil:
			writeJSON(w, 500, map[string]string{"error": "unable to update behavioral change"})
		default:
			writeJSON(w, 200, changeJSON(change))
		}
	})
}
