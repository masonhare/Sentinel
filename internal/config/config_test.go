package config

import (
	"os"
	"reflect"
	"testing"
	"time"
)

func TestCORSOrigins(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  []string
	}{
		{"", []string{"http://localhost:5173", "http://127.0.0.1:5173"}},
		{" http://localhost:3000, ,http://example.test ", []string{"http://localhost:3000", "http://example.test"}},
		{" ", nil},
	} {
		t.Setenv("SENTINEL_CORS_ORIGINS", tc.value)
		if got := LoadFromEnv().CORSOrigins; !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("origins %q: got %v, want %v", tc.value, got, tc.want)
		}
	}
}

func TestLoadFromEnv_Defaults(t *testing.T) {
	// Ensure clean environment for test
	os.Unsetenv("SENTINEL_SERVICE_NAME")
	os.Unsetenv("SENTINEL_ENV")
	os.Unsetenv("SENTINEL_PORT")
	os.Unsetenv("SENTINEL_TIMEOUT")
	os.Unsetenv("SENTINEL_ANALYSIS_INTERVAL")
	os.Unsetenv("SENTINEL_DATABASE_PATH")
	os.Unsetenv("SENTINEL_DB_PATH")
	os.Unsetenv("SENTINEL_FIXTURE_SCENARIO")
	os.Unsetenv("SENTINEL_FIXTURE")

	cfg := LoadFromEnv()
	if cfg.ServiceName != "sentinel" {
		t.Errorf("got ServiceName %q, want %q", cfg.ServiceName, "sentinel")
	}
	if cfg.Environment != "development" {
		t.Errorf("got Environment %q, want %q", cfg.Environment, "development")
	}
	if cfg.Port != 8080 {
		t.Errorf("got Port %d, want 8080", cfg.Port)
	}
	if cfg.Timeout != 5*time.Second {
		t.Errorf("got Timeout %v, want 5s", cfg.Timeout)
	}
	if cfg.AnalysisInterval != 0 {
		t.Errorf("got AnalysisInterval %v, want disabled", cfg.AnalysisInterval)
	}
	if cfg.DatabasePath != "" {
		t.Errorf("got DatabasePath %q, want empty", cfg.DatabasePath)
	}
	if cfg.FixtureScenario != "" {
		t.Errorf("got FixtureScenario %q, want empty", cfg.FixtureScenario)
	}
}

func TestLoadFromEnv_Custom(t *testing.T) {
	t.Setenv("SENTINEL_SERVICE_NAME", "custom-sentinel")
	t.Setenv("SENTINEL_ENV", "production")
	t.Setenv("SENTINEL_PORT", "9090")
	t.Setenv("SENTINEL_TIMEOUT", "10s")
	t.Setenv("SENTINEL_ANALYSIS_INTERVAL", "30s")
	t.Setenv("SENTINEL_DATABASE_PATH", "/tmp/sentinel.db")
	t.Setenv("SENTINEL_FIXTURE_SCENARIO", "volume-spike")

	cfg := LoadFromEnv()
	if cfg.ServiceName != "custom-sentinel" {
		t.Errorf("got ServiceName %q, want %q", cfg.ServiceName, "custom-sentinel")
	}
	if cfg.Environment != "production" {
		t.Errorf("got Environment %q, want %q", cfg.Environment, "production")
	}
	if cfg.Port != 9090 {
		t.Errorf("got Port %d, want 9090", cfg.Port)
	}
	if cfg.Timeout != 10*time.Second {
		t.Errorf("got Timeout %v, want 10s", cfg.Timeout)
	}
	if cfg.AnalysisInterval != 30*time.Second {
		t.Errorf("got AnalysisInterval %v, want 30s", cfg.AnalysisInterval)
	}
	if cfg.DatabasePath != "/tmp/sentinel.db" {
		t.Errorf("got DatabasePath %q, want /tmp/sentinel.db", cfg.DatabasePath)
	}
	if cfg.FixtureScenario != "volume-spike" {
		t.Errorf("got FixtureScenario %q, want volume-spike", cfg.FixtureScenario)
	}
}
