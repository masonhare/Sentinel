package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"project-sentinel/internal/discovery"
	"project-sentinel/internal/learning"
	"project-sentinel/internal/store"
)

// RegisterLearning adds live-learning and device-identity control endpoints.
func (s *Server) RegisterLearning(service *learning.Service, token string, clocks ...func() time.Time) {
	clock := func() time.Time { return time.Now().UTC() }
	if len(clocks) > 0 && clocks[0] != nil {
		clock = clocks[0]
	}
	s.Router.HandleFunc("/api/discovery", func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}
		writeJSON(w, 200, service.DiscoveryReport())
	})
	s.Router.HandleFunc("/api/live/learning", func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}
		if service == nil {
			writeJSON(w, 200, map[string]any{"enabled": false, "phase": "unavailable"})
			return
		}
		status, err := service.Status(r.Context(), clock())
		if err != nil {
			learningFailure(w, err)
			return
		}
		writeJSON(w, 200, status)
	})
	s.Router.HandleFunc("/api/live/learning/{action}", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			writeJSON(w, 405, map[string]string{"error": "use POST"})
			return
		}
		if service == nil {
			writeJSON(w, 409, map[string]string{"error": "live learning requires the capture launcher"})
			return
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			writeJSON(w, 415, map[string]string{"error": "use application/json"})
			return
		}
		if r.PathValue("action") == "heartbeat" && (token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Sentinel-Capture")), []byte(token)) != 1) {
			writeJSON(w, 403, map[string]string{"error": "capture heartbeat token is required"})
			return
		}
		var request struct {
			Discovery *discovery.Settings `json:"discoverySettings"`
			Mode      string              `json:"mode"`
			DeviceID  string              `json:"deviceId"`
			Target    string              `json:"target"`
			RunID     string              `json:"runId"`
			Name      string              `json:"name"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid learning request"})
			return
		}
		if err := decoder.Decode(&struct{}{}); err != io.EOF {
			writeJSON(w, 400, map[string]string{"error": "send one JSON object"})
			return
		}
		now := clock()
		var err error
		switch r.PathValue("action") {
		case "drift-approve", "drift-dismiss":
			err = service.ResolveDrift(r.Context(), request.Target, r.PathValue("action") == "drift-approve", now)
		case "discovery-settings":
			if request.Discovery == nil {
				err = learning.ErrInvalid
			} else {
				err = service.SaveDiscoverySettings(r.Context(), *request.Discovery)
			}
		case "label":
			err = service.Label(r.Context(), request.DeviceID, request.Name)
		case "start":
			err = service.Start(r.Context(), request.Mode, now)
		case "review":
			err = service.Review(r.Context(), now)
		case "approve":
			err = service.Approve(r.Context(), request.DeviceID, now)
		case "cancel":
			err = service.Cancel(r.Context())
		case "link":
			err = service.Link(r.Context(), request.DeviceID, request.Target)
		case "heartbeat":
			err = service.Heartbeat(r.Context(), request.RunID, now)
		default:
			writeJSON(w, 404, map[string]string{"error": "unknown learning action"})
			return
		}
		if err != nil {
			learningFailure(w, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}

func learningFailure(w http.ResponseWriter, err error) {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		writeJSON(w, 503, map[string]string{"error": "learning request canceled"})
		return
	}
	if store.IsStorageExhausted(err) {
		writeJSON(w, http.StatusInsufficientStorage, map[string]string{"error": "insufficient storage: database or disk is full"})
		return
	}
	if errors.Is(err, learning.ErrConflict) || errors.Is(err, learning.ErrInsufficient) {
		writeJSON(w, 409, map[string]string{"error": err.Error()})
		return
	}
	if errors.Is(err, learning.ErrInvalid) {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 500, map[string]string{"error": "live learning storage operation failed"})
}
