package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
	"project-sentinel/internal/httpapi"
)

// The guest workspace has no account database and never initializes portalsync.
// Its API is loopback-only and guarded by a fresh per-run capability passed on
// stdin. The desktop session supplies this capability; it is never put in a URL.
func serveGuest(ctx context.Context, a *app.App, cfg config.Config, api *httpapi.Server, token, static, ready string) error {
	if static == "" || ready == "" {
		return errors.New("guest mode requires bundled UI and a ready-file path")
	}
	if _, err := os.Stat(filepath.Join(static, "index.html")); err != nil {
		return errors.New("bundled guest interface is missing")
	}
	api.LoopbackOnly()
	api.SetAuth(httpapi.AuthConfig{Enabled: true, Token: token, RequireRead: true})
	api.RegisterStatic(static)
	api.RegisterHealth(a, cfg.Environment)
	api.RegisterDiagnostics(a)
	api.RegisterChanges(a.ChangeStore())
	api.RegisterTriage(a.ChangeStore())
	api.RegisterBaselines(a.BaselineStore())
	api.RegisterObservations(a.ObservationStore())
	api.RegisterDevices(a.ObservationStore(), a.ChangeStore(), a.Learning())
	api.RegisterOverview(a.ObservationStore(), a.BaselineStore(), a.ChangeStore())
	api.RegisterReports(a.ObservationStore(), a.BaselineStore(), a.ChangeStore(), a.Learning())
	api.Router.HandleFunc("/api/changes/{id}/explanation", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Sign in to Sentinel to use AI explanations."})
	})
	api.Router.HandleFunc("/api/portal", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]bool{"enabled": false, "guest": true})
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	data, _ := json.Marshal(map[string]string{"url": "http://" + listener.Addr().String()})
	if err = os.WriteFile(ready, data, 0600); err != nil {
		return err
	}
	defer os.Remove(ready)
	return api.Serve(ctx, listener)
}
