package portal

import (
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"project-sentinel/internal/cleanup"
)

// Local setup also works when the operator uses this computer's LAN HTTPS URL.
// Compare socket addresses, never caller-supplied Host or forwarding headers.
func desktopLocalRequest(r *http.Request) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	local, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	return r.TLS != nil && ok && local.IP.Equal(ip)
}

func (s *Server) desktopModeFor(r *http.Request) string {
	if s.DesktopCredentialFile != "" && desktopLocalRequest(r) {
		if _, err := os.Stat(s.DesktopCredentialFile); errors.Is(err, os.ErrNotExist) {
			return s.DesktopMode
		}
	}
	return ""
}

// A desktop launch provisions its initial owned workspace automatically. Once
// paired, browser sign-in and workspace selection cannot redirect its collector.
func (s *Server) desktopCollector(w http.ResponseWriter, r *http.Request, ws string, u User) {
	if s.DesktopCredentialFile == "" || !desktopLocalRequest(r) {
		if r.Method != "GET" {
			failure(w, 403, "Connect this computer from its local browser")
			return
		}
		jsonReply(w, 200, map[string]bool{"available": false})
		return
	}
	s.desktopMu.Lock()
	defer s.desktopMu.Unlock()
	_, err := os.Stat(s.DesktopCredentialFile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		failure(w, 503, "Local collector connection unavailable")
		return
	}
	connected := err == nil
	if r.Method == "GET" {
		jsonReply(w, 200, map[string]any{"available": !connected, "mode": s.DesktopMode})
		return
	}
	if r.Method != "POST" {
		failure(w, 405, "method not allowed")
		return
	}
	if connected {
		// Concurrent browser initialization may retry after the first response was
		// cancelled. Return the existing owned pairing without rotating it.
		key, e := os.ReadFile(s.DesktopCredentialFile)
		var paired string
		if e == nil {
			e = s.Store.db.QueryRowContext(r.Context(), `SELECT workspace FROM portal_collectors WHERE token=?`, hash(string(key))).Scan(&paired)
		}
		if e == nil {
			role, roleErr := s.Store.Role(r.Context(), u.ID, paired)
			if roleErr == nil && role == "owner" {
				jsonReply(w, 200, map[string]string{"workspace": paired})
				return
			}
		}
		failure(w, 409, "This launcher's collector is already connected; signing in cannot redirect it")
		return
	}
	var req struct{}
	if !body(w, r, &req) {
		return
	}
	// An initial desktop connection always uses the account's existing owner
	// workspace. It never creates a second collection or targets an invitation.
	if err = s.clearUnpairedDesktop(r.Context(), ws); err != nil {
		failure(w, 503, "Cannot initialize this workspace's collector")
		return
	}
	if err = os.MkdirAll(filepath.Dir(s.DesktopCredentialFile), 0700); err != nil {
		failure(w, 503, "Cannot save local connection")
		return
	}
	f, err := os.CreateTemp(filepath.Dir(s.DesktopCredentialFile), ".collector-key-*")
	if err != nil {
		failure(w, 503, "Cannot save local connection")
		return
	}
	defer cleanup.Remove(f.Name())
	token, err := s.Store.Pair(r.Context(), ws)
	if err == nil {
		_, err = f.WriteString(token)
	}
	err = errors.Join(err, f.Close())
	if err == nil {
		err = os.Rename(f.Name(), s.DesktopCredentialFile)
	}
	if err != nil {
		cleanup.Report(s.Store.RevokeCollector(r.Context(), ws))
		failure(w, 503, "Cannot save local collector connection; retry setup")
		return
	}
	jsonReply(w, 200, map[string]string{"workspace": ws})
}
