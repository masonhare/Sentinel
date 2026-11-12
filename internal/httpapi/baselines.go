package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"project-sentinel/internal/core"
)

type byteRangeResponse struct {
	Min int64 `json:"min"`
	Max int64 `json:"max"`
}

type connectionRangeResponse struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

type dailyActivityResponse struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type baselineResponse struct {
	NormalDomains      []string                `json:"normalDomains,omitempty"`
	Version            string                  `json:"version,omitempty"`
	Quality            string                  `json:"quality,omitempty"`
	SampleWindows      int                     `json:"sampleWindows,omitempty"`
	ActiveWindows      int                     `json:"activeWindows,omitempty"`
	MedianBytes        int64                   `json:"medianBytes,omitempty"`
	P95Bytes           int64                   `json:"p95Bytes,omitempty"`
	NormalProtocols    []string                `json:"normalProtocols,omitempty"`
	DeviceID           string                  `json:"deviceId"`
	LearnedFrom        time.Time               `json:"learnedFrom"`
	LearnedUntil       time.Time               `json:"learnedUntil"`
	BuiltAt            time.Time               `json:"builtAt"`
	MeasurementWindow  string                  `json:"measurementWindow"`
	NormalDestinations []string                `json:"normalDestinations"`
	NormalVolume       byteRangeResponse       `json:"normalVolume"`
	NormalActivity     []dailyActivityResponse `json:"normalActivity"`
	NormalConnections  connectionRangeResponse `json:"normalConnections"`
}

func baselineJSON(b core.BaselineSnapshot) baselineResponse {
	activity := make([]dailyActivityResponse, 0, len(b.NormalActivity))
	for _, window := range b.NormalActivity {
		activity = append(activity, dailyActivityResponse{window.Start.String(), window.End.String()})
	}
	return baselineResponse{NormalDomains: append([]string(nil), b.NormalDomains...), Version: b.Version, Quality: b.Quality, SampleWindows: b.SampleWindows, ActiveWindows: b.ActiveWindows, MedianBytes: b.MedianBytes, P95Bytes: b.P95Bytes, NormalProtocols: append([]string(nil), b.NormalProtocols...),
		DeviceID: b.DeviceID, LearnedFrom: b.LearnedFrom.UTC(), LearnedUntil: b.LearnedUntil.UTC(), BuiltAt: b.BuiltAt.UTC(),
		MeasurementWindow: b.MeasurementWindow.String(), NormalDestinations: append([]string{}, b.NormalDestinations...),
		NormalVolume: byteRangeResponse{b.NormalVolume.Min, b.NormalVolume.Max}, NormalActivity: activity,
		NormalConnections: connectionRangeResponse{b.NormalConnections.Min, b.NormalConnections.Max},
	}
}

// RegisterBaselines exposes current snapshots through the storage-independent
// reader. Device identifiers retain the store's exact-match semantics.
func (s *Server) RegisterBaselines(reader core.BaselineReader) {
	s.Router.HandleFunc("/api/baselines/{deviceId}", func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}
		b, err := reader.GetCurrent(r.Context(), r.PathValue("deviceId"))
		switch {
		case errors.Is(err, core.ErrInvalidDeviceID):
			writeJSON(w, 400, map[string]string{"error": "invalid device id"})
		case errors.Is(err, core.ErrBaselineNotFound):
			writeJSON(w, 404, map[string]string{"error": "baseline not found"})
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			writeJSON(w, 503, map[string]string{"error": "request canceled"})
		case err != nil:
			writeJSON(w, 500, map[string]string{"error": "unable to retrieve baseline"})
		default:
			if b.DeviceID != r.PathValue("deviceId") || b.Validate() != nil {
				writeJSON(w, 500, map[string]string{"error": "unable to retrieve baseline"})
				return
			}
			writeJSON(w, 200, baselineJSON(b))
		}
	})
}
