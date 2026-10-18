package config

import (
	"strings"
	"testing"
	"time"
)

func TestExplanationConfiguration(t *testing.T) {
	t.Setenv("SENTINEL_LLM_API_KEY", "")
	t.Setenv("SENTINEL_LLM_ENDPOINT", "")
	t.Setenv("SENTINEL_LLM_MODEL", "")
	t.Setenv("SENTINEL_LLM_TIMEOUT", "")
	cfg := LoadFromEnv()
	if cfg.LLMAPIKey != "" || cfg.LLMTimeout != 2*time.Second {
		t.Fatal("incorrect optional defaults")
	}
	// Test only explanation configuration, independent of a user's collection environment.
	cfg = Config{LLMAPIKey: "private-key"}
	if err := cfg.Validate(); err == nil || strings.Contains(err.Error(), "private-key") {
		t.Fatal("missing provider endpoint accepted or secret exposed", err)
	}
	cfg.LLMEndpoint = "https://example.com/v1/chat/completions"
	if err := cfg.Validate(); err == nil {
		t.Fatal("missing model accepted")
	}
	cfg.LLMModel = "configured-model"
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range []string{"file:///tmp/x", "https://user:secret@example.com", "https://example.com?key=secret"} {
		cfg.LLMEndpoint = endpoint
		if err := cfg.Validate(); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("bad endpoint accepted or echoed", err)
		}
	}
	t.Setenv("SENTINEL_LLM_API_KEY", " configured-key ")
	t.Setenv("SENTINEL_LLM_ENDPOINT", " https://example.com/v1/chat/completions ")
	t.Setenv("SENTINEL_LLM_MODEL", " model ")
	t.Setenv("SENTINEL_LLM_TIMEOUT", "750ms")
	loaded := LoadFromEnv()
	if loaded.LLMAPIKey != "configured-key" || loaded.LLMModel != "model" || loaded.LLMTimeout != 750*time.Millisecond || loaded.LLMEndpoint != "https://example.com/v1/chat/completions" {
		t.Fatal("LLM environment was not loaded correctly")
	}
}
