package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/config"
)

func TestRuntimeReportsEffectiveConfigWithoutDatabasePath(t *testing.T) {
	for _, mode := range []string{"memory", "sqlite"} {
		t.Run(mode, func(t *testing.T) {
			cfg := config.Config{LLMAPIKey: "private-llm-key", LLMEndpoint: "https://private-llm-endpoint.example/completions", ServiceName: "sentinel", Environment: "test", Port: 8080, Timeout: 5 * time.Second, AnalysisInterval: 30 * time.Second, FixtureScenario: "volume-spike", CORSOrigins: []string{"http://localhost:5173"}}
			if mode == "sqlite" {
				cfg.DatabasePath = "private/database/path"
			}
			s, _ := New(8080, time.Second, nil)
			s.RegisterRuntime(cfg)
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/runtime", nil))
			var report map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			if w.Code != 200 || report["observationStorage"] != mode || report["findingStorage"] != mode || report["requestTimeout"] != "5s" || report["analysisInterval"] != "30s" || report["scheduledAnalysis"] != true || report["collector"] != "fixture" || strings.Contains(w.Body.String(), "private") {
				t.Fatalf("response %d %s", w.Code, w.Body.String())
			}
			w = httptest.NewRecorder()
			s.Handler().ServeHTTP(w, httptest.NewRequest("PATCH", "/api/runtime", nil))
			if w.Code != 405 {
				t.Fatal("runtime must be read-only")
			}
		})
	}
}
