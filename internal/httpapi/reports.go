package httpapi

import (
	"context"
	"errors"
	"net/http"
	"project-sentinel/internal/core"
	"project-sentinel/internal/report"
	"time"
)

// RegisterReports exposes read-only JSON, Markdown and HTML summaries over any store.
func (s *Server) RegisterReports(observations report.ObservationReader, baselines core.BaselineReader, changes core.ChangeReader, identities report.IdentityReader) {
	s.Router.HandleFunc("/api/reports/summary", func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}
		query := r.URL.Query()
		for key, values := range query {
			if (key != "start" && key != "end" && key != "format") || len(values) != 1 || values[0] == "" {
				writeJSON(w, 400, map[string]string{"error": "use single start/end RFC3339 timestamps and format=json, markdown or html"})
				return
			}
		}
		format := query.Get("format")
		if format == "" {
			format = "json"
		}
		if format != "json" && format != "markdown" && format != "html" {
			writeJSON(w, 400, map[string]string{"error": "format must be json, markdown or html"})
			return
		}
		now := time.Now().UTC()
		end := now
		start := end.Add(-24 * time.Hour)
		if query.Has("start") || query.Has("end") {
			var err error
			start, err = time.Parse(time.RFC3339Nano, query.Get("start"))
			if err != nil {
				writeJSON(w, 400, map[string]string{"error": "start and end must both be RFC3339 timestamps with timezone"})
				return
			}
			end, err = time.Parse(time.RFC3339Nano, query.Get("end"))
			if err != nil {
				writeJSON(w, 400, map[string]string{"error": "start and end must both be RFC3339 timestamps with timezone"})
				return
			}
		}
		if err := report.ValidatePeriod(start, end); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		summary, err := report.Generate(r.Context(), observations, baselines, changes, identities, start, end, now)
		if err != nil {
			status := 500
			message := "unable to generate summary report"
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				status = 503
				message = "report request canceled"
			}
			writeJSON(w, status, map[string]string{"error": message})
			return
		}
		if format == "html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Disposition", `attachment; filename="sentinel-summary.html"`)
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; frame-ancestors 'none'")
			_ = summary.HTML(w)
			return
		}
		if format == "markdown" {
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Disposition", `attachment; filename="sentinel-summary.md"`)
			_ = summary.Markdown(w)
			return
		}
		writeJSON(w, http.StatusOK, summary)
	})
}
