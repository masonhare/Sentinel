package demo_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"net/url"
	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
	"project-sentinel/internal/demo"
	"project-sentinel/internal/explain"
	"project-sentinel/internal/httpapi"
	"project-sentinel/internal/report"
)

func TestExplicitSimulationAIUsesSharedExplanationProvider(t *testing.T) {
	called := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("configured credentials were not forwarded")
		}
		var body struct{ Model string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Model != "test-model" {
			t.Error("configured model was not forwarded")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"The recorded finding requires review."},"finish_reason":"stop"}]}`))
	}))
	defer provider.Close()
	cfg := demo.SafeConfig(config.Config{Port: 8080, Timeout: 60 * time.Second, LLMAPIKey: "test-key", LLMEndpoint: provider.URL, LLMModel: "test-model", LLMTimeout: 20 * time.Second}, "isolated.db")
	if cfg.Timeout != 60*time.Second || cfg.LLMTimeout != 20*time.Second {
		t.Fatal("configured timeouts lost")
	}
	service, err := explain.New(explain.Config{APIKey: cfg.LLMAPIKey, Endpoint: cfg.LLMEndpoint, Model: cfg.LLMModel, Timeout: cfg.LLMTimeout})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	finding, err := core.NewBehavioralChange("synthetic-finding", "10.77.0.10", "New destination", core.RiskLow, []core.Observation{{DeviceID: "10.77.0.10", Destination: "example.test", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: now}}, now)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Explain(context.Background(), finding, nil)
	if err != nil || called != 1 || result.Source != "ai" || result.Fallback {
		t.Fatalf("shared AI path not used: %+v %v", result, err)
	}
}

func TestSeedIsolationDeterminismAndAPI(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 10, 12, 30, 0, 0, time.UTC)
	var first []byte
	for _, name := range []string{"one.db", "two.db"} {
		path := filepath.Join(t.TempDir(), name)
		if err := demo.Seed(ctx, path, now); err != nil {
			t.Fatal(err)
		}
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := demo.Seed(ctx, path, now); err == nil {
			t.Fatal("existing database accepted")
		}
		after, _ := os.ReadFile(path)
		if string(before) != string(after) {
			t.Fatal("existing database modified")
		}
		cfg := demo.SafeConfig(config.Config{Port: 8080}, path)
		a, err := app.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		func() {
			defer a.Close()
			findings, err := a.ChangeStore().List(ctx)
			if err != nil {
				t.Fatal(err)
			}
			diagnostics, err := a.Diagnostics(ctx)
			if err != nil {
				t.Fatal(err)
			}
			dispatch := diagnostics.Dispatcher
			if dispatch.Simulated || dispatch.WebhookAttempts != 0 || dispatch.LastLatencyMS != 0 {
				t.Fatalf("diagnostics must measure actual process activity, not seeded history: %+v", dispatch)
			}

			if len(findings) != 12 {
				t.Fatalf("got %d findings", len(findings))
			}
			rules := map[string]bool{}
			for _, c := range findings {
				for _, r := range []string{"new-device", "new-destination", "volume-spike", "unusual-timing"} {
					if strings.HasPrefix(c.ID, r+"-") {
						rules[r] = true
					}
				}
				if !strings.Contains(c.Notes, "SIMULATED") {
					t.Fatal("missing simulation note")
				}
			}
			if len(rules) != 4 {
				t.Fatalf("missing rule: %v", rules)
			}
			risks := map[string]bool{}
			for _, c := range findings {
				risks[string(c.Risk)] = true
			}
			if len(risks) != 4 {
				t.Fatal("risk examples missing")
			}
			state, err := a.Learning().Status(ctx, now)
			if err != nil || len(state.Versions) != 16 || len(state.Drift) != 1 || len(state.Identities) != 9 || len(state.DNS) != 9 {
				t.Fatalf("missing workflow fixtures: %+v %v", state, err)
			}
			payload, _ := json.Marshal(findings)
			if first == nil {
				first = payload
			} else if string(first) != string(payload) {
				t.Fatal("dataset is not deterministic")
			}
			devices, err := a.ObservationStore().ListDevices(ctx)
			if err != nil || len(devices) != 9 {
				t.Fatalf("inventory: %v %v", devices, err)
			}
			for _, id := range []string{"10.77.0.10", "10.77.0.11", "10.77.0.12", "10.77.0.13"} {
				b, err := a.BaselineStore().GetCurrent(ctx, id)
				if err != nil || b.Version != "baseline-v1" {
					t.Fatalf("baseline %s: %v", id, err)
				}
			}
			server, err := httpapi.New(8080, time.Second, nil)
			if err != nil {
				t.Fatal(err)
			}
			server.RegisterHealth(a, "demo-synthetic")
			server.RegisterDiagnostics(a)
			server.RegisterRuntime(cfg)
			server.RegisterDevices(a.ObservationStore(), a.ChangeStore(), a.Learning())
			server.RegisterLearning(a.Learning(), "")
			server.RegisterChanges(a.ChangeStore())
			server.RegisterReports(a.ObservationStore(), a.BaselineStore(), a.ChangeStore(), nil)
			server.RegisterOverview(a.ObservationStore(), a.BaselineStore(), a.ChangeStore())
			period := url.Values{"start": {now.Add(-24 * time.Hour).Format(time.RFC3339)}, "end": {now.Add(time.Second).Format(time.RFC3339)}}
			// Keep overview period exactly 24 hours and include the current fixture findings.
			period.Set("start", now.Add(time.Second).Add(-24*time.Hour).Format(time.RFC3339))
			get := func(route string) []byte {
				w := httptest.NewRecorder()
				server.Handler().ServeHTTP(w, httptest.NewRequest("GET", route, nil))
				if w.Code != 200 {
					t.Fatalf("%s: %s", route, w.Body.String())
				}
				return w.Body.Bytes()
			}
			var audit report.Summary
			for _, format := range []string{"json", "markdown", "html"} {
				if !strings.Contains(string(get("/api/reports/summary?format="+format+"&"+period.Encode())), "SIMULATED NETWORK DATA") {
					t.Fatalf("%s audit is missing simulation provenance", format)
				}
			}
			if err := json.Unmarshal(get("/api/reports/summary?findings=all&"+period.Encode()), &audit); err != nil {
				t.Fatal(err)
			}
			var overview struct {
				ObservedDevices, DevicesWithBaseline, ChangesInWindow, OpenChanges int
				TotalBytes                                                         int64
			}
			if err := json.Unmarshal(get("/api/overview?"+period.Encode()), &overview); err != nil {
				t.Fatal(err)
			}
			if audit.Totals.Bytes != overview.TotalBytes || audit.Totals.ActiveIdentities != overview.ObservedDevices || audit.Totals.IdentitiesWithBaseline != overview.DevicesWithBaseline || audit.Totals.FindingsInPeriod != overview.ChangesInWindow || audit.Totals.OpenFindingsAllDates != overview.OpenChanges {
				t.Fatalf("audit/dashboard mismatch: %+v %+v", audit.Totals, overview)
			}
			riskCounts := map[core.RiskLevel]int{}
			for _, f := range findings {
				riskCounts[f.Risk]++
			}
			if len(audit.Findings) != len(findings) {
				t.Fatalf("audit omitted saved findings: %d/%d", len(audit.Findings), len(findings))
			}
			for risk, count := range riskCounts {
				if audit.Totals.ByRisk[risk] != count {
					t.Fatalf("audit/alerts risk mismatch: %s", risk)
				}
			}
			for _, f := range audit.Findings {
				if len(f.Evidence) != f.EvidenceCount || f.Notes == "" {
					t.Fatal("audit omitted evidence or review")
				}
			}
			html := string(get("/api/reports/summary?findings=all&format=html&" + period.Encode()))
			for _, f := range findings {
				if !strings.Contains(html, f.ID) {
					t.Fatalf("HTML omitted finding %s", f.ID)
				}
			}

			for _, route := range []string{"/api/health", "/api/health/diagnostics", "/api/runtime", "/api/devices", "/api/changes", "/api/reports/summary?format=html"} {
				w := httptest.NewRecorder()
				server.Handler().ServeHTTP(w, httptest.NewRequest("GET", route, nil))
				if w.Code != 200 {
					t.Fatalf("%s: %d %s", route, w.Code, w.Body.String())
				}
				if route == "/api/devices" {
					var inventory []httpapi.DeviceResponse
					if err := json.Unmarshal(w.Body.Bytes(), &inventory); err != nil {
						t.Fatal(err)
					}
					groups := map[string]int{}
					for _, d := range inventory {
						if d.Identification == nil {
							t.Fatalf("missing identification: %s", d.DeviceID)
						}
						groups[d.Identification.Group]++
						if strings.Contains(d.DeviceID, "demo") {
							t.Fatalf("internal fixture name exposed as address: %s", d.DeviceID)
						}
						if d.DeviceID != "10.77.0.18" {
							b, err := a.BaselineStore().GetCurrent(ctx, d.DeviceID)
							if err != nil || len(b.NormalProtocols) < 3 {
								t.Fatalf("missing supporting profile: %s %v", d.DeviceID, err)
							}
						}
					}
					for _, group := range []string{"Computers", "Mobile devices", "Network equipment", "Printers & scanners", "Media & entertainment", "Storage & servers", "IoT", "Unknown"} {
						if groups[group] == 0 {
							t.Fatalf("empty category %s", group)
						}
					}
				}
				if route == "/api/devices" && (!strings.Contains(w.Body.String(), "10.77.0.10") || !strings.Contains(w.Body.String(), `"confidence":"advertised"`)) {
					t.Fatal("synthetic identity fields missing")
				}
				if strings.Contains(route, "format=html") && !strings.Contains(w.Body.String(), "SIMULATED") {
					t.Fatal("audit is not labeled synthetic")
				}

			}
			if err := a.Learning().ResolveDrift(ctx, "baseline-v2-sensor", true, now); err != nil {
				t.Fatal(err)
			}
			updated, err := a.BaselineStore().GetCurrent(ctx, "10.77.0.12")
			if err != nil || updated.Version != "baseline-v2-sensor" {
				t.Fatalf("drift approval failed: %v", err)
			}
			next, err := a.Learning().Status(ctx, now)
			if err != nil || len(next.Versions) != 17 || next.Drift[0].Status != "approved" {
				t.Fatal("decision history not preserved")
			}
			if err := a.Learning().Label(ctx, "10.77.0.13", "Presenter laptop"); err != nil {
				t.Fatal(err)
			}
			if name, _, _ := a.Learning().DeviceIdentity("10.77.0.13"); name != "Presenter laptop" {
				t.Fatal("label not saved")
			}
			if _, err := a.ResetNetwork(ctx, now); err != nil {
				t.Fatal(err)
			}
			remaining, err := a.ChangeStore().List(ctx)
			if err != nil || len(remaining) != 0 {
				t.Fatal("demo reset failed")
			}

		}()
	}
}

func TestSafeConfigDisablesExternalSideEffects(t *testing.T) {
	cfg := demo.SafeConfig(config.Config{Port: 8080, DatabasePath: "LIVE.db", PCAPStream: true, PCAPPath: "live.pcap", NetFlowListenAddr: ":2055", CaptureToken: "token", CaptureSupervisor: true, AnalysisInterval: time.Second, LLMAPIKey: "secret", AlertWebhookURL: "https://bad.example", DigestWebhookURL: "https://bad.example", AuthEnabled: true, RetentionDays: 1}, "fresh.db")
	if !cfg.DemoMode || cfg.DatabasePath != "fresh.db" || cfg.CollectorSource != config.SourceNone || cfg.PCAPStream || cfg.CaptureSupervisor || cfg.CaptureToken != "" || cfg.LLMAPIKey != "secret" || cfg.AlertWebhookURL != "" || cfg.DigestWebhookURL != "" || cfg.AnalysisInterval != 0 || cfg.RetentionDays != 30 {
		t.Fatalf("unsafe config: %+v", cfg)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	path := filepath.Join(t.TempDir(), "cancel.db")
	if demo.Seed(ctx, path, time.Now()) == nil {
		t.Fatal("cancel ignored")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("cancel created database")
	}
}

func TestScenarioHoursAcrossUTCMidnight(t *testing.T) {
	for _, hour := range []int{4, 5} {
		path := filepath.Join(t.TempDir(), "demo.db")
		if err := demo.Seed(context.Background(), path, time.Date(2026, 11, 10, hour, 30, 0, 0, time.UTC)); err != nil {
			t.Fatalf("hour %d: %v", hour, err)
		}
	}
}
