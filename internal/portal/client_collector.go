package portal

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// A desktop app pairs over authenticated HTTPS from any client computer. The
// surrounding route enforces owner role, session CSRF and same-origin requests.
// Reconnecting with the saved credential never rotates or redirects another source.
func (s *Server) clientCollector(w http.ResponseWriter, r *http.Request, ws string) {
	if r.Method != "POST" {
		w.Header().Set("Allow", "POST")
		failure(w, 405, "use POST")
		return
	}
	if r.TLS == nil && !desktopLocalRequest(r) {
		failure(w, 403, "HTTPS is required to connect a collector")
		return
	}
	var req struct {
		Credential   string `json:"credential"`
		ExistingOnly bool   `json:"existingOnly"`
		RecoverLocal bool   `json:"recoverLocal"`
	}
	if !body(w, r, &req) {
		return
	}
	if len(req.Credential) > 256 {
		failure(w, 400, "invalid collector credential")
		return
	}
	s.desktopMu.Lock()
	defer s.desktopMu.Unlock()
	if err := s.Store.collectorSchema(); err != nil {
		failure(w, 503, "Collector connection unavailable")
		return
	}
	var existing string
	err := s.Store.db.QueryRowContext(r.Context(), `SELECT token FROM portal_collectors WHERE workspace=?`, ws).Scan(&existing)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		failure(w, 503, "Collector connection unavailable")
		return
	}
	if existing != "" {
		// Only the owner on this very computer can discover the old local
		// source. Its saved key and synchronization identity must both match.
		if req.RecoverLocal && desktopLocalRequest(r) && s.LegacyCollectorDirectory != "" {
			dir := s.LegacyCollectorDirectory
			key, e := os.ReadFile(filepath.Join(dir, "collector-key.txt"))
			if e == nil && subtle.ConstantTimeCompare([]byte(existing), []byte(hash(strings.TrimSpace(string(key))))) == 1 && s.matchesLegacySource(r, ws, dir) {
				jsonReply(w, 200, map[string]string{"localCollection": dir})
				return
			}
		}
		if req.Credential != "" && subtle.ConstantTimeCompare([]byte(existing), []byte(hash(req.Credential))) == 1 {
			jsonReply(w, 200, map[string]string{"workspace": ws, "credential": req.Credential})
			return
		}
		failure(w, 409, "This workspace already has a collector. Use its existing desktop app, or contact your server administrator to recover the connection.")
		return
	}
	if req.ExistingOnly {
		failure(w, 409, "The old collector does not match this workspace. Nothing was imported.")
		return
	}
	credential, err := s.Store.Pair(r.Context(), ws)
	if err != nil {
		failure(w, 503, "Could not connect the collector")
		return
	}
	jsonReply(w, 200, map[string]string{"workspace": ws, "credential": credential})
}

func (s *Server) matchesLegacySource(r *http.Request, ws, dir string) bool {
	// Opening read-only prevents recovery from creating a new empty source.
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "collector.db"))+"?mode=ro")
	if err != nil {
		return false
	}
	defer db.Close()
	var raw, source string
	if db.QueryRowContext(r.Context(), `SELECT payload FROM portal_sender_state WHERE id=1`).Scan(&raw) != nil {
		return false
	}
	var state struct{ Source string }
	if json.Unmarshal([]byte(raw), &state) != nil || state.Source == "" {
		return false
	}
	return s.Store.db.QueryRowContext(r.Context(), `SELECT source FROM portal_collectors WHERE workspace=?`, ws).Scan(&source) == nil && source == state.Source
}
