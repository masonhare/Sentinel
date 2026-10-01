package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
)

type ChangeReader interface {
	List() []core.BehavioralChange
	Get(string) (core.BehavioralChange, error)
}

type observationResponse struct {
	DeviceID    string    `json:"deviceId"`
	Destination string    `json:"destination"`
	Protocol    string    `json:"protocol"`
	Bytes       int64     `json:"bytes"`
	Connections int       `json:"connections"`
	ObservedAt  time.Time `json:"observedAt"`
}

type changeResponse struct {
	ID        string                `json:"id"`
	DeviceID  string                `json:"deviceId"`
	Summary   string                `json:"summary"`
	Evidence  []observationResponse `json:"evidence"`
	Risk      core.RiskLevel        `json:"risk"`
	Status    core.ChangeStatus     `json:"status"`
	CreatedAt time.Time             `json:"createdAt"`
	UpdatedAt time.Time             `json:"updatedAt"`
}

func changeJSON(c core.BehavioralChange) changeResponse {
	evidence := make([]observationResponse, 0, len(c.Evidence))
	for _, o := range c.Evidence {
		evidence = append(evidence, observationResponse{o.DeviceID, o.Destination, o.Protocol, o.Bytes, o.Connections, o.ObservedAt.UTC()})
	}
	return changeResponse{c.ID, c.DeviceID, c.Summary, evidence, c.Risk, c.Status, c.CreatedAt.UTC(), c.UpdatedAt.UTC()}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func readMethod(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	w.Header().Set("Allow", "GET, HEAD")
	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	return false
}

// RegisterChanges registers read-only finding routes. Filters are exact,
// case-sensitive and combined with AND. Store ordering is preserved.
func (s *Server) RegisterChanges(reader ChangeReader) {
	s.Router.HandleFunc("/api/changes", func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}
		query := r.URL.Query()
		for key, values := range query {
			if (key != "deviceId" && key != "risk" && key != "status") || len(values) != 1 || strings.TrimSpace(values[0]) == "" {
				writeJSON(w, 400, map[string]string{"error": "filters must be a single nonblank deviceId, risk, or status"})
				return
			}
		}
		device, risk, status := query.Get("deviceId"), core.RiskLevel(query.Get("risk")), core.ChangeStatus(query.Get("status"))
		if (risk != "" && !risk.Valid()) || (status != "" && !status.Valid()) {
			writeJSON(w, 400, map[string]string{"error": "invalid risk or status"})
			return
		}
		if r.Context().Err() != nil {
			writeJSON(w, 503, map[string]string{"error": "request canceled"})
			return
		}
		result := make([]changeResponse, 0)
		for _, c := range reader.List() {
			if device != "" && c.DeviceID != device || risk != "" && c.Risk != risk || status != "" && c.Status != status {
				continue
			}
			result = append(result, changeJSON(c))
		}
		writeJSON(w, 200, result)
	})
	s.Router.HandleFunc("/api/changes/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}
		if r.Context().Err() != nil {
			writeJSON(w, 503, map[string]string{"error": "request canceled"})
			return
		}
		c, err := reader.Get(r.PathValue("id"))
		if errors.Is(err, store.ErrChangeNotFound) {
			writeJSON(w, 404, map[string]string{"error": "behavioral change not found"})
			return
		}
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "unable to retrieve behavioral change"})
			return
		}
		writeJSON(w, 200, changeJSON(c))
	})
}
