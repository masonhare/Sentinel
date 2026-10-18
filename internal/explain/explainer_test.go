package explain

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/baseline"
	"project-sentinel/internal/collect"
	"project-sentinel/internal/core"
	"project-sentinel/internal/detect"
)

func fixtureFindings(t *testing.T) ([]core.BehavioralChange, map[string]core.BaselineSnapshot) {
	t.Helper()
	normal := collect.NormalEvaluationScenario()
	start := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
	features, err := baseline.ExtractFeatures(normal.Observations, start, start.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	snapshots, err := baseline.Build(features, start.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	reader := fixtureBaseline{}
	for _, b := range snapshots {
		reader[b.DeviceID] = b
	}
	detector, err := detect.New(reader, detect.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	var findings []core.BehavioralChange
	for _, scenario := range collect.ChangedEvaluationScenarios() {
		start := scenario.Observations[0].ObservedAt.Truncate(time.Hour)
		changes, err := detector.Detect(context.Background(), scenario.Observations, start, start.Add(time.Hour), start.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		findings = append(findings, changes...)
	}
	return findings, reader
}

type fixtureBaseline map[string]core.BaselineSnapshot

func (f fixtureBaseline) GetCurrent(_ context.Context, id string) (core.BaselineSnapshot, error) {
	b, ok := f[id]
	if !ok {
		return b, core.ErrBaselineNotFound
	}
	return b, nil
}

func TestTemplateEvidenceAndHistoricalContext(t *testing.T) {
	findings, baselines := fixtureFindings(t)
	service, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 4 {
		t.Fatal("missing fixture rules")
	}
	for _, c := range findings {
		var b *core.BaselineSnapshot
		if snap, ok := baselines[c.DeviceID]; ok {
			b = &snap
		}
		first, err := service.Explain(context.Background(), c, b)
		if err != nil {
			t.Fatal(err)
		}
		second, err := service.Explain(context.Background(), c, b)
		if err != nil || first != second || first.Source != "template" || first.Fallback || !strings.Contains(first.Text, "not proof of an attack") || !strings.Contains(first.Text, c.DeviceID) {
			t.Fatalf("bad template %+v %v", first, err)
		}
	}
	c := findings[0]
	b := baselines["laptop-a"]
	b.DeviceID = c.DeviceID
	result, err := service.Explain(context.Background(), c, &b)
	if err != nil || !strings.Contains(result.Text, "when detection ran") || !strings.Contains(result.Text, "available now") {
		t.Fatalf("misleading historical explanation: %+v %v", result, err)
	}
	c.Evidence = nil
	result, err = service.Explain(context.Background(), c, nil)
	if err != nil || !strings.Contains(result.Text, "No supporting observations") {
		t.Fatal(result, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.Explain(ctx, c, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	b.DeviceID = "wrong"
	if _, err := service.Explain(context.Background(), c, &b); err == nil {
		t.Fatal("accepted another device's baseline")
	}
}

func TestProviderPromptAndProvenance(t *testing.T) {
	findings, baselines := fixtureFindings(t)
	c := findings[1]
	b := baselines[c.DeviceID]
	c.Notes = "PRIVATE ANALYST NOTE"
	c.ReviewedBy = "PRIVATE REVIEWER"
	called := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer test-key" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("incorrect provider request")
		}
		var payload struct {
			Model    string                           `json:"model"`
			Messages []struct{ Role, Content string } `json:"messages"`
			Stream   bool                             `json:"stream"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if payload.Model != "test-model" || payload.Stream || len(payload.Messages) != 2 {
			t.Error("bad chat request")
		}
		if len(payload.Messages) == 2 {
			if payload.Messages[0].Role != "system" || !strings.Contains(payload.Messages[0].Content, "untrusted data") || !strings.Contains(payload.Messages[0].Content, "Do not invent") {
				t.Error("missing grounding instructions")
			}
			text := payload.Messages[1].Content
			if !strings.Contains(text, "92000000") || !strings.Contains(text, "7000000") || strings.Contains(text, c.Notes) || strings.Contains(text, c.ReviewedBy) {
				t.Error("incorrect evidence bounds")
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"The recorded traffic exceeded the baseline threshold. Review the evidence; this does not establish an attack."},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()
	service, err := New(Config{APIKey: "test-key", Endpoint: server.URL, Model: "test-model", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Explain(context.Background(), c, &b)
	if err != nil || called != 1 || result.Source != "ai" || result.Model != "test-model" || result.Fallback || result.ChangeID != c.ID {
		t.Fatal(result, err)
	}
	c.Evidence = nil
	result, err = service.Explain(context.Background(), c, &b)
	if err != nil || called != 1 || result.Source != "template" {
		t.Fatal("empty evidence invoked provider", result, err)
	}
}

func TestProviderFailuresFallBack(t *testing.T) {
	findings, _ := fixtureFindings(t)
	c := findings[0]
	for _, tc := range []struct {
		name, body string
		status     int
		slow       bool
	}{
		{"malformed", "{", 200, false},
		{"empty", `{"choices":[]}`, 200, false},
		{"wrong type", `{"choices":[{"message":{"content":4}}]}`, 200, false},
		{"blank text", `{"choices":[{"message":{"role":"assistant","content":" "},"finish_reason":"stop"}]}`, 200, false},
		{"truncated", `{"choices":[{"message":{"role":"assistant","content":"Incomplete"},"finish_reason":"length"}]}`, 200, false},
		{"oversized", strings.Repeat("x", 65537), 200, false},
		{"unauthorized", "do not expose provider diagnostics or secrets", 401, false},
		{"timeout", "", 200, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.slow {
					time.Sleep(80 * time.Millisecond)
				}
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			}))
			defer server.Close()
			service, err := New(Config{APIKey: "secret-key", Endpoint: server.URL, Model: "model", Timeout: 20 * time.Millisecond})
			if err != nil {
				t.Fatal(err)
			}
			result, err := service.Explain(context.Background(), c, nil)
			if err != nil || result.Source != "template" || !result.Fallback || result.FallbackReason == "" || strings.Contains(result.Text, "secret-key") {
				t.Fatal(result, err)
			}
			if tc.slow && result.FallbackReason != "provider_timeout" {
				t.Fatal(result)
			}
		})
	}
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	endpoint := server.URL
	server.Close()
	service, err := New(Config{APIKey: "key", Endpoint: endpoint, Model: "model", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Explain(context.Background(), c, nil)
	if err != nil || !result.Fallback || result.Source != "template" {
		t.Fatal("offline fallback", result, err)
	}
}

func TestPromptBoundedAndProviderValidation(t *testing.T) {
	findings, _ := fixtureFindings(t)
	c := findings[0]
	c.Summary = strings.Repeat("s", 100000)
	o := c.Evidence[0]
	o.Destination = strings.Repeat("d", 100000)
	o.Protocol = strings.Repeat("p", 100000)
	c.Evidence = nil
	for i := 0; i < 100; i++ {
		c.Evidence = append(c.Evidence, o)
	}
	prompt, err := EvidencePrompt(c, nil)
	if err != nil || len(prompt) > 32000 || !strings.Contains(prompt, `"sampleTruncated":true`) {
		t.Fatal("prompt not bounded", len(prompt), err)
	}
	for _, cfg := range []Config{{APIKey: "key", Endpoint: "file:///tmp/x", Model: "model"}, {APIKey: "key", Endpoint: "https://user:pass@example.com", Model: "model"}, {APIKey: "key", Endpoint: "https://example.com"}, {APIKey: "key", Endpoint: "https://example.com?key=secret", Model: "model"}} {
		if _, err := New(cfg); err == nil {
			t.Fatal("invalid provider configuration accepted")
		}
	}
}

func TestProviderBodyTimeoutAndCallerCancellation(t *testing.T) {
	findings, _ := fixtureFindings(t)
	for _, cancelCaller := range []bool{false, true} {
		started := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(200)
			w.(http.Flusher).Flush()
			close(started)
			<-r.Context().Done()
		}))
		timeout := 30 * time.Millisecond
		if cancelCaller {
			timeout = time.Second
		}
		service, err := New(Config{APIKey: "key", Endpoint: server.URL, Model: "test", Timeout: timeout})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		type outcome struct {
			result Result
			err    error
		}
		done := make(chan outcome, 1)
		go func() { r, e := service.Explain(ctx, findings[0], nil); done <- outcome{r, e} }()
		select {
		case <-started:
		case <-time.After(time.Second):
			cancel()
			server.Close()
			t.Fatal("provider was not called")
		}
		if cancelCaller {
			cancel()
		}
		got := <-done
		cancel()
		server.Close()
		if cancelCaller {
			if !errors.Is(got.err, context.Canceled) {
				t.Fatal("caller cancellation was masked", got.err)
			}
		} else if got.err != nil || !got.result.Fallback || got.result.FallbackReason != "provider_timeout" {
			t.Fatal("body timeout did not fall back", got)
		}
	}
}

func TestProviderRedirectDoesNotForwardCredentials(t *testing.T) {
	findings, _ := fixtureFindings(t)
	received := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { received++ }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	service, err := New(Config{APIKey: "private-key", Endpoint: redirect.URL, Model: "test", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Explain(context.Background(), findings[0], nil)
	if err != nil || !result.Fallback || received != 0 {
		t.Fatal("provider redirect was followed", result, err)
	}
}

func TestSafeProviderFailureDiagnostics(t *testing.T) {
	findings, _ := fixtureFindings(t)
	for _, tc := range []struct {
		status int
		reason string
	}{
		{400, "provider_invalid_request"}, {401, "provider_authentication_failed"},
		{403, "provider_permission_denied"}, {404, "provider_endpoint_or_model_not_found"},
		{429, "provider_quota_or_rate_limit"}, {503, "provider_http_error"},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			w.Write([]byte("secret-provider-body"))
		}))
		service, err := New(Config{APIKey: "secret-api-key", Endpoint: server.URL, Model: "test", Timeout: time.Second})
		if err != nil {
			t.Fatal(err)
		}
		result, err := service.Explain(context.Background(), findings[0], nil)
		server.Close()
		if err != nil || result.FallbackReason != tc.reason || result.ProviderHTTPStatus != tc.status || !result.Fallback {
			t.Fatal(result, err)
		}
		encoded, _ := json.Marshal(result)
		if strings.Contains(string(encoded), "secret-") {
			t.Fatal("diagnostics leaked provider data")
		}
	}
}
