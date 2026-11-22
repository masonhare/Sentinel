package httpapi

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"

	"project-sentinel/internal/config"
)

// RegisterRuntime exposes effective non-secret configuration for inspection.
// It does not mutate configuration or expose database filesystem paths.
func (s *Server) RegisterRuntime(cfg config.Config) {
	// Set provenance during route configuration, before serving requests.
	s.simulation.Store(cfg.DemoMode)
	s.Router.HandleFunc("/api/runtime", func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}
		if r.Context().Err() != nil {
			writeJSON(w, 503, map[string]string{"error": "request canceled"})
			return
		}
		storage := "memory"
		if strings.TrimSpace(cfg.DatabasePath) != "" {
			storage = "sqlite"
		}
		collector := cfg.CollectorSource
		if collector == "" {
			if cfg.FixtureScenario != "" {
				collector = "fixture"
			} else if cfg.PCAPPath != "" {
				collector = "pcap"
			} else if cfg.FlowPath != "" {
				collector = "flow"
			} else {
				collector = "none"
			}
		}
		session := ""
		if cfg.DemoMode {
			session = fmt.Sprintf("%x", sha256.Sum256([]byte(cfg.DatabasePath)))
		}
		collectionAvailable := cfg.DemoMode || (collector == "pcap" && cfg.PCAPStream) || collector == "netflow"
		sourceLabel := ""
		if cfg.DemoMode {
			sourceLabel = "Synthetic observation stream"
		}
		writeJSON(w, 200, map[string]any{"demoSession": session,
			"networkCollectionAvailable": collectionAvailable, "collectorLabel": sourceLabel,
			"demoMode": cfg.DemoMode, "service": cfg.ServiceName, "environment": cfg.Environment, "port": cfg.Port,
			"requestTimeout": cfg.Timeout.String(), "analysisInterval": cfg.AnalysisInterval.String(),
			"scheduledAnalysis": cfg.AnalysisInterval > 0, "observationStorage": storage,
			"baselineStorage": storage, "findingStorage": storage, "collector": collector,
			"pcapStreaming":   collector == "pcap" && cfg.PCAPStream,
			"fixtureScenario": cfg.FixtureScenario, "corsOrigins": append([]string{}, cfg.CORSOrigins...),
			"authEnabled": cfg.AuthEnabled, "authRequireRead": cfg.AuthRequireRead,
			"retentionDays": cfg.RetentionDays, "retentionInterval": cfg.RetentionInterval.String(),
		})
	})
}
