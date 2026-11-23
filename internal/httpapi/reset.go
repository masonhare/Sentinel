package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"project-sentinel/internal/store"
)

// NetworkResetFunc clears active collection history and returns its cutover time.
type NetworkResetFunc func(context.Context, time.Time) (time.Time, error)

// RegisterNetworkReset adds the confirmed network-reset endpoint.
// Reset accepts the local API origin and explicitly configured loopback website
// origins. The dev proxy rewrites Host to the backend but retains browser Origin.
// Other origins, simple form posts, and missing confirmation are rejected.
func (s *Server) RegisterNetworkReset(reset NetworkResetFunc, available bool) {
	s.Router.HandleFunc("/api/network/reset", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			writeJSON(w, 405, map[string]string{"error": "use POST"})
			return
		}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || !net.ParseIP(host).IsLoopback() {
			writeJSON(w, 403, map[string]string{"error": "reset is only available from this computer"})
			return
		}
		requestHost := r.Host
		if h, _, err := net.SplitHostPort(r.Host); err == nil {
			requestHost = h
		}
		if requestHost != "localhost" && !net.ParseIP(requestHost).IsLoopback() {
			writeJSON(w, 403, map[string]string{"error": "use the localhost website to reset"})
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, ok := localResetOrigin(origin)
			if !ok || (u.Host != r.Host && !s.resetOrigins[origin]) {
				writeJSON(w, 403, map[string]string{"error": "cross-origin reset is not permitted"})
				return
			}
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || r.Header.Get("X-Sentinel-Reset") != "network" {
			writeJSON(w, 415, map[string]string{"error": "use the reset confirmation dialog"})
			return
		}
		if !available || reset == nil {
			writeJSON(w, 409, map[string]string{"error": "reset requires live desktop capture; start Sentinel with start.cmd"})
			return
		}
		var request struct {
			Confirmation string `json:"confirmation"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid reset confirmation"})
			return
		}
		if err := decoder.Decode(&struct{}{}); err != io.EOF || request.Confirmation != "RESET NETWORK" {
			writeJSON(w, 400, map[string]string{"error": "type RESET NETWORK to confirm clearing the active network database"})
			return
		}
		cutoff, err := reset(r.Context(), time.Now().UTC())
		if err != nil {
			if store.IsStorageExhausted(err) {
				writeJSON(w, http.StatusInsufficientStorage, map[string]string{"error": "insufficient storage: database or disk is full"})
				return
			}
			writeJSON(w, 500, map[string]string{"error": "network reset failed; refresh and check the service log"})
			return
		}
		writeJSON(w, 200, map[string]any{"resetAt": cutoff, "message": "Active network history cleared. New collection starts at the reset boundary; baselines need to be learned again."})
	})
}

func localResetOrigin(origin string) (*url.URL, bool) {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, false
	}
	host := u.Hostname()
	return u, host == "localhost" || net.ParseIP(host).IsLoopback()
}
