package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"project-sentinel/internal/core"
)

type activityBucket struct {
	Start       time.Time `json:"start"`
	Bytes       int64     `json:"bytes"`
	Connections int       `json:"connections"`
}

type overviewResponse struct {
	Start               time.Time        `json:"start"`
	End                 time.Time        `json:"end"`
	KnownDevices        int              `json:"knownDevices"`
	ObservedDevices     int              `json:"observedDevices"`
	OpenChanges         int              `json:"openChanges"`
	ChangesInWindow     int              `json:"changesInWindow"`
	DevicesWithBaseline int              `json:"devicesWithBaseline"`
	TotalBytes          int64            `json:"totalBytes"`
	TotalConnections    int              `json:"totalConnections"`
	Activity            []activityBucket `json:"activity"`
}

// RegisterOverview aggregates recorded observations in an explicit 24-hour
// window. Baseline coverage is a count, not a confidence or accuracy score.
func (s *Server) RegisterOverview(observations core.ObservationStore, baselines core.BaselineReader, changes ChangeReader) {
	s.Router.HandleFunc("/api/overview", func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}
		end := time.Now().UTC()
		start := end.Add(-24 * time.Hour)
		query := r.URL.Query()
		for key, values := range query {
			if (key != "start" && key != "end") || len(values) != 1 || values[0] == "" {
				writeJSON(w, 400, map[string]string{"error": "use a single start and end timestamp"})
				return
			}
		}
		if len(query) != 0 {
			var err error
			start, err = parseObservationTimestamp(query.Get("start"))
			if err != nil {
				writeJSON(w, 400, map[string]string{"error": "invalid start timestamp"})
				return
			}
			end, err = parseObservationTimestamp(query.Get("end"))
			if err != nil {
				writeJSON(w, 400, map[string]string{"error": "invalid end timestamp"})
				return
			}
			if core.ValidateObservationWindow(start, end) != nil || end.Sub(start) != 24*time.Hour {
				writeJSON(w, 400, map[string]string{"error": "overview window must be exactly 24 hours"})
				return
			}
		}
		fail := func(err error) {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || r.Context().Err() != nil {
				writeJSON(w, 503, map[string]string{"error": "request canceled"})
			} else {
				writeJSON(w, 500, map[string]string{"error": "unable to retrieve overview"})
			}
		}
		devices, err := observations.ListDevices(r.Context())
		if err != nil {
			fail(err)
			return
		}
		if s.localAddress != nil {
			filtered := make([]core.DeviceTraffic, 0, len(devices))
			for _, d := range devices {
				if s.inScope(d.DeviceID) {
					filtered = append(filtered, d)
				}
			}
			devices = filtered
		}
		report := overviewResponse{Start: start.UTC(), End: end.UTC(), KnownDevices: len(devices), Activity: make([]activityBucket, 24)}
		for i := range report.Activity {
			report.Activity[i].Start = start.Add(time.Duration(i) * time.Hour).UTC()
		}
		for _, device := range devices {
			items, err := observations.ListObservations(r.Context(), device.DeviceID, start, end)
			if err != nil {
				fail(err)
				return
			}
			if len(items) > 0 {
				report.ObservedDevices++
			}
			for _, observation := range items {
				if observation.ObservedAt.Before(start) || !observation.ObservedAt.Before(end) {
					continue
				}
				index := int(observation.ObservedAt.Sub(start) / time.Hour)
				report.TotalBytes += observation.Bytes
				report.TotalConnections += observation.Connections
				report.Activity[index].Bytes += observation.Bytes
				report.Activity[index].Connections += observation.Connections
			}
			_, err = baselines.GetCurrent(r.Context(), device.DeviceID)
			if err == nil {
				report.DevicesWithBaseline++
			} else if !errors.Is(err, core.ErrBaselineNotFound) {
				fail(err)
				return
			}
		}
		if changes != nil {
			changesList, err := core.ListChangeSummaries(r.Context(), changes)
			if err != nil {
				fail(err)
				return
			}
			for _, change := range changesList {
				if !s.inScope(change.DeviceID) {
					continue
				}
				if change.Status == core.StatusDetected || change.Status == core.StatusReviewing {
					report.OpenChanges++
				}
				if !change.CreatedAt.Before(start) && change.CreatedAt.Before(end) {
					report.ChangesInWindow++
				}
			}
		}
		if err := r.Context().Err(); err != nil {
			fail(err)
			return
		}
		writeJSON(w, 200, report)
	})
}
