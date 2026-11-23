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

// ChangeReviewer exposes the shared finding-review contract to HTTP handlers.
type ChangeReviewer = core.ChangeReviewer

// RegisterTriage adds partial review updates alongside RegisterChanges' read routes.
func (s *Server) RegisterTriage(reviewer core.ChangeReviewer) {
	s.Router.HandleFunc("PATCH /api/changes/{id}", func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			writeJSON(w, 415, map[string]string{"error": "Content-Type must be application/json"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 32768)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()

		var fields map[string]json.RawMessage
		if err := decoder.Decode(&fields); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				writeJSON(w, 413, map[string]string{"error": "request body too large"})
				return
			}
			writeJSON(w, 400, map[string]string{"error": "body must be a review object"})
			return
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			writeJSON(w, 400, map[string]string{"error": "body must be one JSON object"})
			return
		}
		var update core.ReviewUpdate
		for key, raw := range fields {
			var value string
			if string(raw) == "null" || json.Unmarshal(raw, &value) != nil {
				writeJSON(w, 400, map[string]string{"error": "review fields must be non-null strings"})
				return
			}
			switch key {
			case "status":
				status := core.ChangeStatus(value)
				update.Status = &status
			case "notes":
				update.Notes = &value
			case "reviewedBy":
				update.ReviewedBy = &value
			default:
				writeJSON(w, 400, map[string]string{"error": "unknown review field"})
				return
			}
		}
		if err := update.Validate(); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		var change core.BehavioralChange
		if annotator, ok := reviewer.(core.ChangeAnnotator); ok {
			change, err = annotator.UpdateReview(r.Context(), r.PathValue("id"), update, time.Now().UTC())
		} else if update.Status != nil && update.Notes == nil && update.ReviewedBy == nil {
			change, err = reviewer.UpdateStatus(r.Context(), r.PathValue("id"), *update.Status, time.Now().UTC())
		} else {
			writeJSON(w, 501, map[string]string{"error": "review annotations are unavailable"})
			return
		}

		switch {
		case errors.Is(err, core.ErrChangeNotFound), errors.Is(err, core.ErrInvalidChangeID):
			writeJSON(w, 404, map[string]string{"error": "behavioral change not found"})
		case errors.Is(err, core.ErrInvalidReviewStatus), errors.Is(err, core.ErrInvalidReviewUpdate):
			writeJSON(w, 400, map[string]string{"error": err.Error()})
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			writeJSON(w, 503, map[string]string{"error": "request canceled"})
		case store.IsStorageExhausted(err):
			writeJSON(w, http.StatusInsufficientStorage, map[string]string{"error": "insufficient storage: database or disk is full"})
		case err != nil:
			writeJSON(w, 500, map[string]string{"error": "unable to update behavioral change"})
		default:
			writeJSON(w, 200, changeJSON(change))
		}
	})
}
