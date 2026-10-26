package httpapi

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// AuthConfig defines token authentication and access control configuration for the HTTP API.
type AuthConfig struct {
	Enabled     bool
	Token       string
	RequireRead bool
}

// SetAuth updates the server's authentication configuration.
func (s *Server) SetAuth(auth AuthConfig) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	s.auth = auth
}

// Auth returns the server's current authentication configuration.
func (s *Server) Auth() AuthConfig {
	s.authMu.RLock()
	defer s.authMu.RUnlock()
	return s.auth
}

// authMiddleware wraps the handler with dynamic server authentication.
func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg := s.Auth()
		checkAuth(cfg, next).ServeHTTP(w, r)
	})
}

// AuthMiddleware creates a standalone HTTP middleware for enforcing bearer token authentication.
func AuthMiddleware(cfg AuthConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return checkAuth(cfg, next)
	}
}

func checkAuth(cfg AuthConfig, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// If auth is disabled, allow all requests without restriction.
		if !cfg.Enabled {
			next.ServeHTTP(w, r)
			return
		}

		// CORS preflight requests must never be blocked by authentication.
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}

		// Static assets, favicon, index.html outside /api/ do not require authentication.
		if !strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api" {
			next.ServeHTTP(w, r)
			return
		}

		// Service health check remains unauthenticated for container orchestrators and probes.
		if r.URL.Path == "/api/health" {
			next.ServeHTTP(w, r)
			return
		}

		isMutating := r.Method == http.MethodPost ||
			r.Method == http.MethodPatch ||
			r.Method == http.MethodPut ||
			r.Method == http.MethodDelete

		needsAuth := isMutating || (cfg.RequireRead && (r.Method == http.MethodGet || r.Method == http.MethodHead))

		if !needsAuth {
			next.ServeHTTP(w, r)
			return
		}

		authHeader := r.Header.Get("Authorization")
		if strings.TrimSpace(authHeader) == "" {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized: missing authorization header"})
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid authorization scheme, expected Bearer <token>"})
			return
		}

		token := strings.TrimSpace(parts[1])
		if subtle.ConstantTimeCompare([]byte(token), []byte(cfg.Token)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized: invalid token"})
			return
		}

		next.ServeHTTP(w, r)
	})
}
