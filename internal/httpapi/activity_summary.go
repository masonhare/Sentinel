package httpapi

import (
	"context"
	"errors"
	"net/http"
	"project-sentinel/internal/core"
)

// ActivitySummaryHandler serves a bounded device activity summary.
func ActivitySummaryHandler(reader core.ObservationReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}
		if reader == nil {
			writeJSON(w, 500, map[string]string{"error": "observation reader not configured"})
			return
		}
		q := r.URL.Query()
		for key, values := range q {
			if (key != "deviceId" && key != "start" && key != "end") || len(values) != 1 {
				writeJSON(w, 400, map[string]string{"error": "expected deviceId, start and end"})
				return
			}
		}
		id := q.Get("deviceId")
		start, e1 := parseObservationTimestamp(q.Get("start"))
		end, e2 := parseObservationTimestamp(q.Get("end"))
		if id == "" || e1 != nil || e2 != nil || core.ValidateObservationWindow(start, end) != nil {
			writeJSON(w, 400, map[string]string{"error": "deviceId and a valid [start,end) window are required"})
			return
		}
		result, err := core.SummarizeActivity(r.Context(), reader, id, start, end)
		if err != nil {
			status := 500
			if errors.Is(err, core.ErrInvalidDeviceID) {
				status = 400
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || r.Context().Err() != nil {
				status = 503
			}
			writeJSON(w, status, map[string]string{"error": "unable to summarize device activity"})
			return
		}
		writeJSON(w, 200, result)
	}
}
