package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"project-sentinel/internal/core"
)

// DeviceResponse represents the JSON contract for a single network device in the inventory.
type DeviceResponse struct {
	ID               string    `json:"id"`
	DeviceID         string    `json:"deviceId"`
	Name             string    `json:"name"`
	IPAddress        string    `json:"ipAddress"`
	Type             string    `json:"type"`
	Status           string    `json:"status"`
	LastSeen         time.Time `json:"lastSeen"`
	TotalBytes       int64     `json:"totalBytes"`
	TotalConnections int       `json:"totalConnections"`
	OpenChangeCount  int       `json:"openChangeCount"`
}

// DevicesHandler returns an http.HandlerFunc that lists known devices with
// traffic totals and open behavioral change counts.
func DevicesHandler(deviceReader core.DeviceReader, changeReader ChangeReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}

		if r.Context().Err() != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "request canceled"})
			return
		}

		if deviceReader == nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "device reader not configured"})
			return
		}

		devices, err := deviceReader.ListDevices(r.Context())
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || r.Context().Err() != nil {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "request canceled"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unable to retrieve devices"})
			return
		}

		openChanges := make(map[string]int)
		if changeReader != nil {
			changes, err := changeReader.List(r.Context())
			if err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || r.Context().Err() != nil {
					writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "request canceled"})
					return
				}
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unable to retrieve devices"})
				return
			}
			for _, change := range changes {
				if change.Status == core.StatusDetected || change.Status == core.StatusReviewing {
					openChanges[change.DeviceID]++
				}
			}
		}

		result := make([]DeviceResponse, 0, len(devices))
		for _, d := range devices {
			result = append(result, DeviceResponse{
				ID:               d.DeviceID,
				DeviceID:         d.DeviceID,
				Name:             d.DeviceID,
				IPAddress:        d.DeviceID,
				Type:             "Device",
				Status:           "online",
				LastSeen:         d.LastSeen.UTC(),
				TotalBytes:       d.TotalBytes,
				TotalConnections: d.TotalConnections,
				OpenChangeCount:  openChanges[d.DeviceID],
			})
		}

		writeJSON(w, http.StatusOK, result)
	}
}

// RegisterDevices registers the device inventory endpoint on Server's router.
func (s *Server) RegisterDevices(deviceReader core.DeviceReader, changeReader ChangeReader) {
	s.Router.HandleFunc("/api/devices", DevicesHandler(deviceReader, changeReader))
}
