package portal

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"project-sentinel/internal/core"
)

// Backend groups the handler and stores for one workspace replica.
type Backend struct {
	Handler http.Handler
	Changes core.ChangeReader
	Close   func() error
	Replica *sql.DB
	Reload  func(context.Context) error
	SetDemo func(bool)
}

// Factory opens the backend for a workspace identifier.
type Factory func(string) (Backend, error)

// Server owns the configured HTTP routes and service dependencies.
type Server struct {
	accountMu                sync.RWMutex
	DesktopCredentialFile    string
	LegacyCollectorDirectory string
	DesktopMode              string
	DemoAccounts             bool
	desktopMu                sync.Mutex
	evidenceMu               sync.RWMutex
	Email                    *EmailService
	Store                    *Store
	PublicURL                string
	Factory                  Factory
	Static                   http.Handler
	mu                       sync.Mutex
	backends                 map[string]Backend
	controls                 map[string]waitingControl
}

const cookieName = "sentinel_portal_session"

// New initializes this package's service with the supplied dependencies.
func New(s *Store, f Factory, static http.Handler) *Server {
	return &Server{Store: s, Factory: f, Static: static, backends: map[string]Backend{}, controls: map[string]waitingControl{}}
}

// Close releases the receiver's owned resources.
func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var e error
	for _, b := range s.backends {
		if b.Close != nil {
			e = errors.Join(e, b.Close())
		}
	}
	return e
}
func jsonReply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, status int, message string) {
	jsonReply(w, status, map[string]string{"error": message})
}
func body(w http.ResponseWriter, r *http.Request, v any) bool {
	if strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
		failure(w, 415, "use application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32768)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		failure(w, 400, "invalid request object")
		return false
	}
	return true
}
func mutating(r *http.Request) bool { return r.Method != "GET" && r.Method != "HEAD" }
func (s *Server) backend(ws string) (Backend, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.backends[ws]
	if ok {
		return b, nil
	}
	b, e := s.Factory(ws)
	if e == nil {
		if b.SetDemo != nil {
			state, err := s.Store.Collector(context.Background(), ws)
			if err != nil {
				if b.Close != nil {
					_ = b.Close()
				}
				return Backend{}, err
			}
			b.SetDemo(state.Demo)
		}
		s.backends[ws] = b
	}
	return b, e
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		w.Header().Set("Cache-Control", "no-store")
		s.Static.ServeHTTP(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == "/api/portal/account/delete" || r.URL.Path == "/api/portal/reset-password" {
		s.accountMu.Lock()
		defer s.accountMu.Unlock()
	} else {
		s.accountMu.RLock()
		defer s.accountMu.RUnlock()
	}
	// Strict origin validation also covers unauthenticated login/registration (login CSRF).
	if r.URL.Path == "/api/collector/sync" {
		s.evidenceMu.Lock()
		defer s.evidenceMu.Unlock()
		s.syncCollector(w, r)
		return
	}
	if mutating(r) {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		if r.Header.Get("Origin") != scheme+"://"+r.Host {
			failure(w, 403, "same-origin request required")
			return
		}
	}
	path := r.URL.Path
	if s.passwordRecovery(w, r) {
		return
	}
	if path == "/api/portal" && r.Method == "GET" {
		jsonReply(w, 200, map[string]any{"enabled": true, "demoAccounts": s.DemoAccounts, "collectionMode": s.DesktopMode})
		return
	}
	if (path == "/api/portal/login" || path == "/api/portal/register") && r.Method == "POST" {
		var req struct {
			Name       string `json:"name"`
			Email      string `json:"email"`
			Password   string `json:"password"`
			Invitation string `json:"invitation"`
		}
		if !body(w, r, &req) {
			return
		}
		if len(req.Password) > 1024 {
			failure(w, 400, "password too long")
			return
		}
		client, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !s.Store.Attempt(r.Context(), "client:"+client) || !s.Store.Attempt(r.Context(), client+strings.ToLower(req.Email)) {
			failure(w, 429, "too many attempts; try again in 15 minutes")
			return
		}
		var u User
		var err error
		if strings.HasSuffix(path, "register") {
			u, err = s.Store.Register(r.Context(), req.Name, req.Email, req.Password, req.Invitation)
		} else {
			u, err = s.Store.Login(r.Context(), req.Email, req.Password)
		}
		if err != nil {
			if strings.HasSuffix(path, "register") {
				if errors.Is(err, ErrAccountExists) {
					failure(w, 409, "An account with this email already exists. Sign in instead.")
				} else if errors.Is(err, ErrDenied) {
					failure(w, 400, "This invitation is expired, already used, or for a different email. Open a new invitation or create your account without it.")
				} else {
					failure(w, 400, "Could not create your account. Enter your name, a valid email and a password of at least 12 characters. If you already have an account, sign in.")
				}
			} else {
				failure(w, 400, "Email or password is incorrect. Try again.")
			}
			return
		}
		token, csrf, err := s.Store.Session(r.Context(), u)
		if err != nil {
			failure(w, 500, "could not create session")
			return
		}
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: 43200})
		jsonReply(w, 200, map[string]any{"user": u, "csrf": csrf, "desktopMode": s.desktopModeFor(r)})
		return
	}
	if path == "/api/portal/invitation-details" && r.Method == "POST" {
		var req struct {
			Token string `json:"token"`
		}
		if !body(w, r, &req) {
			return
		}
		details, err := s.Store.Invitation(r.Context(), req.Token)
		if err != nil {
			failure(w, 400, "Invitation expired, used, revoked, or unavailable")
		} else {
			jsonReply(w, 200, details)
		}
		return
	}
	cookie, e := r.Cookie(cookieName)
	if e != nil {
		failure(w, 401, "sign in to Sentinel")
		return
	}
	u, csrf, e := s.Store.Authenticate(r.Context(), cookie.Value)
	if e != nil {
		failure(w, 401, "session expired; sign in again")
		return
	}
	if mutating(r) && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Sentinel-CSRF")), []byte(csrf)) != 1 {
		failure(w, 403, "session verification failed")
		return
	}
	if s.accountAction(w, r, u) {
		return
	}
	if path == "/api/portal/me" && r.Method == "GET" {
		jsonReply(w, 200, map[string]any{"user": u, "csrf": csrf, "desktopMode": s.desktopModeFor(r)})
		return
	}
	if path == "/api/portal/logout" && r.Method == "POST" {
		if s.Store.Logout(r.Context(), cookie.Value) != nil {
			failure(w, 500, "sign out failed")
			return
		}
		http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
		jsonReply(w, 200, map[string]bool{"ok": true})
		return
	}
	if path == "/api/portal/workspaces" && r.Method == "GET" {
		list, e := s.Store.Workspaces(r.Context(), u)
		if e != nil {
			failure(w, 500, "workspaces unavailable")
			return
		}
		for i := range list {
			state, err := s.Store.Collector(r.Context(), list[i].ID)
			if err != nil {
				failure(w, 503, "collector status unavailable")
				return
			}
			list[i].CollectionStatus = state.Status
		}
		jsonReply(w, 200, list)
		return
	}
	if path == "/api/portal/accept" && r.Method == "POST" {
		var req struct {
			Token string `json:"token"`
		}
		if !body(w, r, &req) {
			return
		}
		if s.Store.Accept(r.Context(), u, req.Token) != nil {
			failure(w, 403, "invitation expired, used, revoked, or addressed to another account")
			return
		}
		jsonReply(w, 200, map[string]bool{"ok": true})
		return
	}
	ws := r.Header.Get("X-Sentinel-Workspace")
	role, e := s.Store.Role(r.Context(), u.ID, ws)
	if e != nil {
		failure(w, 403, "workspace access unavailable")
		return
	}
	if path == "/api/portal/leave" && r.Method == "POST" {
		if role != "investigator" {
			failure(w, 403, "Only investigators can leave a shared workspace")
			return
		}
		if err := s.Store.Leave(r.Context(), u.ID, ws); err != nil {
			failure(w, 503, "Could not leave workspace. Try again.")
			return
		}
		jsonReply(w, 200, map[string]bool{"ok": true})
		return
	}
	if s.Email != nil && s.Email.handle(w, r, ws, role, u) {
		return
	}
	if strings.HasPrefix(path, "/api/portal/") {
		if role != "owner" {
			failure(w, 403, "workspace owner permission required")
			return
		}
		if path == "/api/portal/desktop-collector" {
			s.desktopCollector(w, r, ws, u)
			return
		}
		if path == "/api/portal/client-collector" {
			s.clientCollector(w, r, ws)
			return
		}
		switch {
		case path == "/api/portal/access" && r.Method == "GET":
			value, err := s.Store.Access(r.Context(), ws)
			if err != nil {
				failure(w, 503, "Workspace access list unavailable")
				return
			}
			jsonReply(w, 200, value)
		case path == "/api/portal/revoke-invite" && r.Method == "POST":
			var req struct {
				ID string `json:"id"`
			}
			if !body(w, r, &req) {
				return
			}
			if _, err := s.Store.db.ExecContext(r.Context(), `DELETE FROM portal_invites WHERE token=? AND workspace=? AND used=0`, req.ID, ws); err != nil {
				failure(w, 503, "Could not revoke invitation")
				return
			}
			jsonReply(w, 200, map[string]bool{"ok": true})
		case path == "/api/portal/pair-collector" && r.Method == "POST":
			token, e := s.Store.Pair(r.Context(), ws)
			if e != nil {
				failure(w, 503, "could not pair collector")
				return
			}
			jsonReply(w, 200, map[string]string{"credential": token, "workspace": ws})
		case path == "/api/portal/revoke-collector" && r.Method == "POST":
			if s.Store.RevokeCollector(r.Context(), ws) != nil {
				failure(w, 503, "could not revoke collector")
				return
			}
			jsonReply(w, 200, map[string]bool{"ok": true})
		case path == "/api/portal/rename" && r.Method == "POST":
			var req struct {
				Name string `json:"name"`
			}
			if !body(w, r, &req) {
				return
			}
			if s.Store.Rename(r.Context(), ws, req.Name) != nil {
				failure(w, 400, "invalid workspace name")
				return
			}
			jsonReply(w, 200, map[string]bool{"ok": true})
		case (path == "/api/portal/invite" || path == "/api/portal/revoke") && r.Method == "POST":
			var req struct {
				Email     string `json:"email"`
				SendEmail bool   `json:"sendEmail"`
			}
			if !body(w, r, &req) {
				return
			}
			if strings.HasSuffix(path, "revoke") {
				if s.Store.Revoke(r.Context(), ws, req.Email) != nil {
					failure(w, 400, "could not revoke access")
					return
				}
				jsonReply(w, 200, map[string]bool{"ok": true})
				return
			}
			if req.SendEmail && strings.TrimSpace(req.Email) == "" {
				failure(w, 400, "Enter an email address to email an invitation")
				return
			}
			token, e := s.Store.Invite(r.Context(), ws, req.Email)
			if e != nil {
				failure(w, 400, "valid recipient email required")
				return
			}
			value := map[string]string{"token": token}
			if s.PublicURL != "" {
				value["invitationURL"] = strings.TrimRight(s.PublicURL, "/") + "/?invite=" + token
			}
			if req.SendEmail {
				value["emailState"] = "not_queued"
				if s.Email == nil {
					value["emailError"] = "Email delivery is unavailable; share the private link instead"
				} else {
					id, link, err := s.Email.queueInvitation(r.Context(), ws, u, req.Email, token)
					if err != nil {
						value["emailError"] = err.Error()
					} else {
						value["emailState"] = "queued"
						value["deliveryID"] = id
						value["invitationURL"] = link
					}
				}
			}
			jsonReply(w, 200, value)
		default:
			failure(w, 404, "portal action not found")
		}
		return
	}
	b, e := s.backend(ws)
	if e != nil {
		failure(w, 503, "workspace storage unavailable")
		return
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if s.collectorView(w, r, ws, role) {
		return
	}
	if len(parts) >= 3 && parts[0] == "api" && parts[1] == "changes" {
		id := parts[2]
		if (len(parts) == 4 && parts[3] == "history") || (len(parts) == 3 && r.Method == "PATCH") {
			if _, e = b.Changes.Get(r.Context(), id); e != nil {
				failure(w, 404, "finding unavailable in this workspace")
				return
			}
			if len(parts) == 4 && r.Method == "GET" {
				events, e := s.Store.Events(r.Context(), ws, id)
				if e != nil {
					failure(w, 503, "history unavailable")
					return
				}
				jsonReply(w, 200, events)
				return
			}
			if (len(parts) == 4 && r.Method == "POST") || (len(parts) == 3 && r.Method == "PATCH") {
				var req struct {
					Comment string `json:"comment"`
					Status  string `json:"status"`
				}
				if !body(w, r, &req) {
					return
				}
				req.Comment = strings.TrimSpace(req.Comment)
				validStatus := req.Status == "" || req.Status == string(core.StatusReviewing) || req.Status == string(core.StatusExplained) || req.Status == string(core.StatusDismissed)
				if utf8.RuneCountInString(req.Comment) > 4000 || !validStatus || (req.Comment == "" && req.Status == "") {
					failure(w, 400, "provide a comment up to 4000 bytes or a valid review status")
					return
				}
				s.evidenceMu.Lock()
				// A reset may have completed while this review waited for the lock.
				if _, e = b.Changes.Get(r.Context(), id); e != nil {
					s.evidenceMu.Unlock()
					failure(w, 404, "finding unavailable after network reset")
					return
				}
				e = s.Store.Append(r.Context(), ws, id, u, req.Comment, req.Status)
				s.evidenceMu.Unlock()
				if e != nil {
					failure(w, 503, "review was not saved")
					return
				}
				if len(parts) == 4 {
					jsonReply(w, 201, map[string]bool{"ok": true})
					return
				}
				copy := r.Clone(r.Context())
				copy.Method = "GET"
				copy.Body = nil
				b.Handler.ServeHTTP(w, copy)
				return
			}
			failure(w, 405, "use GET or POST for history")
			return
		}
	}
	// Fail closed: W9-10 will explicitly add owner collector/learning controls.
	if mutating(r) {
		failure(w, 403, "this operation is not enabled in the account portal")
		return
	}
	if role != "owner" && (path == "/api/health/diagnostics" || path == "/api/runtime/settings") {
		failure(w, 403, "workspace owner permission required")
		return
	}
	b.Handler.ServeHTTP(w, r)
}

// Reader overlays central review outcomes on source evidence. Detection risk and
// legacy notes are unchanged; report readers additionally include attributed history.
type Reader struct {
	Source         core.ChangeReader
	Store          *Store
	Workspace      string
	IncludeHistory bool
}

// Get returns one finding with its workspace review overlay.
func (r Reader) Get(ctx context.Context, id string) (core.BehavioralChange, error) {
	c, e := r.Source.Get(ctx, id)
	if e != nil {
		return c, e
	}
	return r.overlay(ctx, c)
}

// List returns stored findings with workspace review overlays.
func (r Reader) List(ctx context.Context) ([]core.BehavioralChange, error) {
	all, e := r.Source.List(ctx)
	if e != nil {
		return nil, e
	}
	for i := range all {
		all[i], e = r.overlay(ctx, all[i])
		if e != nil {
			return nil, e
		}
	}
	return all, nil
}

// ListSummaries returns finding summaries without full evidence payloads.
func (r Reader) ListSummaries(ctx context.Context) ([]core.BehavioralChange, error) {
	all, err := core.ListChangeSummaries(ctx, r.Source)
	if err != nil {
		return nil, err
	}
	for i := range all {
		all[i], err = r.overlay(ctx, all[i])
		if err != nil {
			return nil, err
		}
	}
	return all, nil
}
func (r Reader) overlay(ctx context.Context, c core.BehavioralChange) (core.BehavioralChange, error) {
	events, e := r.Store.Events(ctx, r.Workspace, c.ID)
	if e != nil {
		return c, e
	}
	if r.IncludeHistory && c.Notes != "" {
		c.Notes = "Unverified legacy note (" + c.ReviewedBy + "): " + c.Notes
	}
	for _, v := range events {
		if v.Status != "" {
			c.Status = core.ChangeStatus(v.Status)
			c.UpdatedAt, _ = time.Parse(time.RFC3339Nano, v.At)
		}
		if r.IncludeHistory {
			c.Notes += "\n" + v.At + " | " + v.Author + " | " + v.Comment
			if v.Status != "" {
				c.Notes += " | Review outcome: " + v.Status
			}
		}
	}
	return c, nil
}
