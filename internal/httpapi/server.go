// Package httpapi provides the HTTP transport for Sentinel's API handlers.
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"project-sentinel/internal/cleanup"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Server exposes a router for later endpoint registration. Configure routes
// before serving. The same timeout bounds requests and graceful shutdown.
type Server struct {
	simulation   atomic.Bool
	localAddress func(string) bool
	resetOrigins map[string]bool
	Router       *http.ServeMux
	http         *http.Server
	timeout      time.Duration
	staticDir    string
	authMu       sync.RWMutex
	auth         AuthConfig
}

// New initializes this package's service with the supplied dependencies.
func New(port int, timeout time.Duration, origins []string) (*Server, error) {
	if port < 1 || port > 65535 {
		return nil, errors.New("HTTP port must be between 1 and 65535")
	}
	if timeout <= 0 {
		return nil, errors.New("HTTP timeout must be positive")
	}
	router := http.NewServeMux()
	resetOrigins := make(map[string]bool)
	for _, origin := range origins {
		if _, ok := localResetOrigin(origin); ok {
			resetOrigins[origin] = true
		}
	}
	s := &Server{
		Router: router, timeout: timeout, resetOrigins: resetOrigins,
	}
	router.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if s.staticDir != "" && !strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api" {
			cleanPath := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
			filePath := filepath.Join(s.staticDir, cleanPath)
			rel, err := filepath.Rel(s.staticDir, filePath)
			if err == nil && !strings.HasPrefix(rel, "..") {
				if fi, err := os.Stat(filePath); err == nil && !fi.IsDir() {
					http.ServeFile(w, r, filePath)
					return
				}
				indexPath := filepath.Join(s.staticDir, "index.html")
				if _, err := os.Stat(indexPath); err == nil {
					http.ServeFile(w, r, indexPath)
					return
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		if _, err := fmt.Fprintln(w, `{"error":"not found"}`); err != nil {
			return
		}
	})
	handler := cors(s.authMiddleware(http.TimeoutHandler(router, timeout, `{"error":"request timed out"}`)), origins)
	s.http = &http.Server{
		Addr: fmt.Sprintf(":%d", port), Handler: handler,
		ReadHeaderTimeout: timeout, ReadTimeout: timeout,
		// Leave time for TimeoutHandler to write its timeout response.
		WriteTimeout: timeout + time.Second, IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}
	return s, nil
}

// LoopbackOnly restricts an isolated demo server to this machine.
func (s *Server) LoopbackOnly() {
	_, port, _ := net.SplitHostPort(s.http.Addr)
	s.http.Addr = net.JoinHostPort("127.0.0.1", port)
}

// RegisterStatic configures the HTTP server to serve pre-built static assets (e.g. Vite SPA)
// from the provided directory. API routes are preserved.
func (s *Server) RegisterStatic(dir string) {
	s.staticDir = dir
}

// Handler returns the configured HTTP handler stack.
func (s *Server) Handler() http.Handler { return s.http.Handler }

// ListenAndServe reports bind errors and otherwise serves until canceled.
func (s *Server) ListenAndServe(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", s.http.Addr)
	if err != nil {
		return fmt.Errorf("listen HTTP: %w", err)
	}
	return s.Serve(ctx, listener)
}

// Serve takes ownership of listener. Cancellation stops accepting requests and
// allows active handlers to finish; deadline expiry force-closes connections.
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	if err := ctx.Err(); err != nil {
		cleanup.Close(listener)
		return err
	}
	done := make(chan error, 1)
	go func() { done <- s.http.Serve(listener) }()
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), s.timeout)
		defer cancel()
		err := s.http.Shutdown(shutdownCtx)
		if err != nil {
			err = errors.Join(err, s.http.Close())
		}
		serveErr := <-done
		if !errors.Is(serveErr, http.ErrServerClosed) {
			err = errors.Join(err, serveErr)
		}
		return err
	}
}

func cors(next http.Handler, origins []string) http.Handler {
	allowed := make(map[string]bool)
	for _, origin := range origins {
		if origin != "" {
			allowed[origin] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		origin := r.Header.Get("Origin")
		if origin != "" {
			// Same-origin module scripts and browser mutations are valid even when
			// the server's own address is not a configured cross-origin frontend.
			scheme := "http"
			if r.TLS != nil {
				scheme = "https"
			}
			sameOrigin := origin == scheme+"://"+r.Host
			if !allowed[origin] && !sameOrigin {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
		}
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			w.Header().Add("Vary", "Access-Control-Request-Method")
			w.Header().Add("Vary", "Access-Control-Request-Headers")
			method := r.Header.Get("Access-Control-Request-Method")
			if method != "GET" && method != "PATCH" && method != "POST" && method != "OPTIONS" {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, PATCH, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
