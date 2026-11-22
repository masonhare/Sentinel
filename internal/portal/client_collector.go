package portal

import (
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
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
		if req.Credential != "" && subtle.ConstantTimeCompare([]byte(existing), []byte(hash(req.Credential))) == 1 {
			jsonReply(w, 200, map[string]string{"workspace": ws, "credential": req.Credential})
			return
		}
		failure(w, 409, "This workspace already has a collector. Use its existing desktop app, or revoke the old collector in Workspace access before connecting this computer.")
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
