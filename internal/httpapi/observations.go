package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"project-sentinel/internal/core"
)

func observationJSON(o core.Observation) observationResponse {
	return observationResponse{
		DeviceID:    o.DeviceID,
		Destination: o.Destination,
		Protocol:    o.Protocol,
		Bytes:       o.Bytes,
		Connections: o.Connections,
		ObservedAt:  o.ObservedAt.UTC(),
	}
}

func parseObservationTimestamp(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse("2006-01-02T15:04:05", s); err == nil {
		return t.UTC(), nil
	}
	return time.Time{}, errors.New("expected RFC3339 format")
}

// ObservationsHandler returns an http.HandlerFunc that queries historical observations
// by device ID and a [start, end) time window, supporting an optional protocol filter.
func ObservationsHandler(reader core.ObservationReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}

		deviceID := strings.TrimSpace(r.URL.Query().Get("deviceId"))
		if deviceID == "" {
			deviceID = strings.TrimSpace(r.URL.Query().Get("device_id"))
		}
		if deviceID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "deviceId is required"})
			return
		}

		startStr := strings.TrimSpace(r.URL.Query().Get("start"))
		if startStr == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "start timestamp is required"})
			return
		}
		start, err := parseObservationTimestamp(startStr)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid start timestamp; must be RFC3339 format"})
			return
		}

		endStr := strings.TrimSpace(r.URL.Query().Get("end"))
		if endStr == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "end timestamp is required"})
			return
		}
		end, err := parseObservationTimestamp(endStr)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid end timestamp; must be RFC3339 format"})
			return
		}

		if err := core.ValidateObservationWindow(start, end); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid observation window: end must be after start"})
			return
		}

		if r.Context().Err() != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "request canceled"})
			return
		}

		observations, err := reader.ListObservations(r.Context(), deviceID, start, end)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || r.Context().Err() != nil {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "request canceled"})
				return
			}
			if errors.Is(err, core.ErrInvalidDeviceID) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid device id"})
				return
			}
			if errors.Is(err, core.ErrInvalidObservationWindow) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid observation window: end must be after start"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unable to retrieve observations"})
			return
		}

		protocol := strings.TrimSpace(r.URL.Query().Get("protocol"))
		if protocol != "" {
			filtered := make([]core.Observation, 0, len(observations))
			for _, obs := range observations {
				if strings.EqualFold(obs.Protocol, protocol) {
					filtered = append(filtered, obs)
				}
			}
			observations = filtered
		}

		result := make([]observationResponse, 0, len(observations))
		for _, obs := range observations {
			result = append(result, observationJSON(obs))
		}

		writeJSON(w, http.StatusOK, result)
	}
}

// RegisterObservations registers the observation query endpoint on Server's router.
func (s *Server) RegisterObservations(reader core.ObservationReader) {
	s.Router.HandleFunc("/api/observations/summary", ActivitySummaryHandler(reader))
	s.Router.HandleFunc("/api/observations", ObservationsHandler(reader))
}
