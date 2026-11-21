package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"project-sentinel/internal/core"
)

// ChangeReader exposes the shared finding-read contract to HTTP handlers.
type ChangeReader = core.ChangeReader

type observationResponse struct {
	DeviceID    string    `json:"deviceId"`
	Destination string    `json:"destination"`
	Protocol    string    `json:"protocol"`
	Bytes       int64     `json:"bytes"`
	Connections int       `json:"connections"`
	ObservedAt  time.Time `json:"observedAt"`
}

type changeResponse struct {
	RiskAssessment     *core.RiskAssessment    `json:"riskAssessment,omitempty"`
	BaselineVersion    string                  `json:"baselineVersion,omitempty"`
	DetectedBaseline   *baselineResponse       `json:"detectedBaseline,omitempty"`
	Notes              string                  `json:"notes"`
	ReviewedBy         string                  `json:"reviewedBy"`
	NotesUpdatedAt     *time.Time              `json:"notesUpdatedAt"`
	ID                 string                  `json:"id"`
	DeviceID           string                  `json:"deviceId"`
	Summary            string                  `json:"summary"`
	Evidence           []observationResponse   `json:"evidence"`
	Risk               core.RiskLevel          `json:"risk"`
	Status             core.ChangeStatus       `json:"status"`
	CreatedAt          time.Time               `json:"createdAt"`
	UpdatedAt          time.Time               `json:"updatedAt"`
	NotificationStatus core.NotificationStatus `json:"notificationStatus"`
	NotifiedAt         *time.Time              `json:"notifiedAt"`
	NotificationError  string                  `json:"notificationError,omitempty"`
}

func changeJSON(c core.BehavioralChange) changeResponse {
	evidence := make([]observationResponse, 0, len(c.Evidence))
	for _, o := range c.Evidence {
		evidence = append(evidence, observationResponse{o.DeviceID, o.Destination, o.Protocol, o.Bytes, o.Connections, o.ObservedAt.UTC()})
	}
	var annotated *time.Time
	if !c.NotesUpdatedAt.IsZero() {
		stamp := c.NotesUpdatedAt.UTC()
		annotated = &stamp
	}
	var notified *time.Time
	if !c.NotifiedAt.IsZero() {
		stamp := c.NotifiedAt.UTC()
		notified = &stamp
	}
	notifStatus := c.NotificationStatus
	if notifStatus == "" {
		notifStatus = core.NotificationNone
	}
	response := changeResponse{RiskAssessment: c.RiskAssessment,
		Notes:              c.Notes,
		ReviewedBy:         c.ReviewedBy,
		NotesUpdatedAt:     annotated,
		ID:                 c.ID,
		DeviceID:           c.DeviceID,
		Summary:            c.Summary,
		Evidence:           evidence,
		Risk:               c.Risk,
		Status:             c.Status,
		CreatedAt:          c.CreatedAt.UTC(),
		UpdatedAt:          c.UpdatedAt.UTC(),
		NotificationStatus: notifStatus,
		NotifiedAt:         notified,
		NotificationError:  c.NotificationError,
	}
	if c.DetectedBaseline != nil {
		snapshot := baselineJSON(*c.DetectedBaseline)
		response.DetectedBaseline = &snapshot
		response.BaselineVersion = c.DetectedBaseline.Version
	}
	return response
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
func (s *Server) RegisterChanges(reader core.ChangeReader) {
	s.Router.HandleFunc("/api/changes", func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}
		query := r.URL.Query()
		for key, values := range query {
			if (key != "deviceId" && key != "risk" && key != "status" && key != "view") || len(values) != 1 || strings.TrimSpace(values[0]) == "" {
				writeJSON(w, 400, map[string]string{"error": "filters must be a single nonblank deviceId, risk, or status"})
				return
			}
		}
		if view := query.Get("view"); view != "" && view != "summary" {
			writeJSON(w, 400, map[string]string{"error": "view must be summary"})
			return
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
		var changes []core.BehavioralChange
		var err error
		if query.Get("view") == "summary" {
			changes, err = core.ListChangeSummaries(r.Context(), reader)
		} else {
			changes, err = reader.List(r.Context())
		}
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || r.Context().Err() != nil {
				writeJSON(w, 503, map[string]string{"error": "request canceled"})
				return
			}
			writeJSON(w, 500, map[string]string{"error": "unable to retrieve behavioral changes"})
			return
		}
		result := make([]changeResponse, 0)
		for _, c := range changes {
			if !s.inScope(c.DeviceID) {
				continue
			}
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
		c, err := reader.Get(r.Context(), r.PathValue("id"))
		switch {
		case errors.Is(err, core.ErrChangeNotFound), errors.Is(err, core.ErrInvalidChangeID):
			writeJSON(w, 404, map[string]string{"error": "behavioral change not found"})
			return
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			writeJSON(w, 503, map[string]string{"error": "request canceled"})
			return
		case err != nil:
			writeJSON(w, 500, map[string]string{"error": "unable to retrieve behavioral change"})
			return
		default:
			writeJSON(w, 200, changeJSON(c))
		}
	})
}
