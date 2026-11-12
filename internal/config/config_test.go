package config

import (
	"os"
	"reflect"
	"strings"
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
	os.Unsetenv("SENTINEL_COLLECTOR_SOURCE")
	os.Unsetenv("SENTINEL_COLLECTOR")
	os.Unsetenv("SENTINEL_PCAP_PATH")
	os.Unsetenv("SENTINEL_PCAP_STREAM")
	os.Unsetenv("SENTINEL_FLOW_PATH")
	os.Unsetenv("SENTINEL_FLOW_LOG_PATH")
	os.Unsetenv("SENTINEL_FLOW_FORMAT")
	os.Unsetenv("SENTINEL_NETFLOW_LISTEN_ADDR")
	os.Unsetenv("SENTINEL_STREAM_FLUSH_INTERVAL")
	os.Unsetenv("SENTINEL_STREAM_INTERVAL")
	os.Unsetenv("SENTINEL_STATIC_DIR")
	os.Unsetenv("SENTINEL_ALERT_WEBHOOK_URL")
	os.Unsetenv("SENTINEL_ALERT_MIN_RISK")
	os.Unsetenv("SENTINEL_ALERT_TIMEOUT")
	os.Unsetenv("SENTINEL_ALERT_COOLDOWN")
	os.Unsetenv("SENTINEL_AUTH_ENABLED")
	os.Unsetenv("SENTINEL_AUTH_TOKEN")
	os.Unsetenv("SENTINEL_AUTH_REQUIRE_READ")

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
	if cfg.CollectorSource != "" {
		t.Errorf("got CollectorSource %q, want empty", cfg.CollectorSource)
	}
	if cfg.PCAPPath != "" {
		t.Errorf("got PCAPPath %q, want empty", cfg.PCAPPath)
	}
	if cfg.PCAPStream != false {
		t.Errorf("got PCAPStream %v, want false", cfg.PCAPStream)
	}
	if cfg.FlowPath != "" {
		t.Errorf("got FlowPath %q, want empty", cfg.FlowPath)
	}
	if cfg.FlowFormat != "" {
		t.Errorf("got FlowFormat %q, want empty", cfg.FlowFormat)
	}
	if cfg.NetFlowListenAddr != "" {
		t.Errorf("got NetFlowListenAddr %q, want empty", cfg.NetFlowListenAddr)
	}
	if cfg.StreamFlushInterval != 10*time.Second {
		t.Errorf("got StreamFlushInterval %v, want 10s", cfg.StreamFlushInterval)
	}
	if cfg.StaticDir != "" {
		t.Errorf("got StaticDir %q, want empty", cfg.StaticDir)
	}
	if cfg.AlertWebhookURL != "" {
		t.Errorf("got AlertWebhookURL %q, want empty", cfg.AlertWebhookURL)
	}
	if cfg.AlertMinRisk != "medium" {
		t.Errorf("got AlertMinRisk %q, want medium", cfg.AlertMinRisk)
	}
	if cfg.AlertTimeout != 5*time.Second {
		t.Errorf("got AlertTimeout %v, want 5s", cfg.AlertTimeout)
	}
	if cfg.AlertCooldown != 1*time.Hour {
		t.Errorf("got AlertCooldown %v, want 1h", cfg.AlertCooldown)
	}
	if cfg.AuthEnabled != false {
		t.Errorf("got AuthEnabled %v, want false", cfg.AuthEnabled)
	}
	if cfg.AuthToken != "" {
		t.Errorf("got AuthToken %q, want empty", cfg.AuthToken)
	}
	if cfg.AuthRequireRead != false {
		t.Errorf("got AuthRequireRead %v, want false", cfg.AuthRequireRead)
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
	t.Setenv("SENTINEL_COLLECTOR_SOURCE", "fixture")
	t.Setenv("SENTINEL_PCAP_PATH", "")
	t.Setenv("SENTINEL_PCAP_STREAM", "true")
	t.Setenv("SENTINEL_FLOW_PATH", "")
	t.Setenv("SENTINEL_FLOW_FORMAT", "")
	t.Setenv("SENTINEL_NETFLOW_LISTEN_ADDR", ":2055")
	t.Setenv("SENTINEL_STREAM_FLUSH_INTERVAL", "5s")
	t.Setenv("SENTINEL_STATIC_DIR", "/app/web")
	t.Setenv("SENTINEL_ALERT_WEBHOOK_URL", "https://hooks.slack.com/services/test")
	t.Setenv("SENTINEL_ALERT_MIN_RISK", "critical")
	t.Setenv("SENTINEL_ALERT_TIMEOUT", "15s")
	t.Setenv("SENTINEL_ALERT_COOLDOWN", "2h")
	t.Setenv("SENTINEL_AUTH_ENABLED", "true")
	t.Setenv("SENTINEL_AUTH_TOKEN", "super-secret-token")
	t.Setenv("SENTINEL_AUTH_REQUIRE_READ", "true")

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
	if cfg.CollectorSource != "fixture" {
		t.Errorf("got CollectorSource %q, want fixture", cfg.CollectorSource)
	}
	if cfg.PCAPStream != true {
		t.Errorf("got PCAPStream %v, want true", cfg.PCAPStream)
	}
	if cfg.NetFlowListenAddr != ":2055" {
		t.Errorf("got NetFlowListenAddr %q, want :2055", cfg.NetFlowListenAddr)
	}
	if cfg.StreamFlushInterval != 5*time.Second {
		t.Errorf("got StreamFlushInterval %v, want 5s", cfg.StreamFlushInterval)
	}
	if cfg.StaticDir != "/app/web" {
		t.Errorf("got StaticDir %q, want /app/web", cfg.StaticDir)
	}
	if cfg.AlertWebhookURL != "https://hooks.slack.com/services/test" {
		t.Errorf("got AlertWebhookURL %q, want https://hooks.slack.com/services/test", cfg.AlertWebhookURL)
	}
	if cfg.AlertMinRisk != "critical" {
		t.Errorf("got AlertMinRisk %q, want critical", cfg.AlertMinRisk)
	}
	if cfg.AlertTimeout != 15*time.Second {
		t.Errorf("got AlertTimeout %v, want 15s", cfg.AlertTimeout)
	}
	if cfg.AlertCooldown != 2*time.Hour {
		t.Errorf("got AlertCooldown %v, want 2h", cfg.AlertCooldown)
	}
	if cfg.AuthEnabled != true {
		t.Errorf("got AuthEnabled %v, want true", cfg.AuthEnabled)
	}
	if cfg.AuthToken != "super-secret-token" {
		t.Errorf("got AuthToken %q, want super-secret-token", cfg.AuthToken)
	}
	if cfg.AuthRequireRead != true {
		t.Errorf("got AuthRequireRead %v, want true", cfg.AuthRequireRead)
	}
}

func TestLoadFromEnv_SourceInference(t *testing.T) {
	// Ensure clean collector source
	os.Unsetenv("SENTINEL_COLLECTOR_SOURCE")
	os.Unsetenv("SENTINEL_COLLECTOR")
	os.Unsetenv("SENTINEL_NETFLOW_LISTEN_ADDR")

	t.Run("infers fixture from scenario", func(t *testing.T) {
		t.Setenv("SENTINEL_FIXTURE_SCENARIO", "volume-spike")
		t.Setenv("SENTINEL_PCAP_PATH", "")
		t.Setenv("SENTINEL_FLOW_PATH", "")
		t.Setenv("SENTINEL_NETFLOW_LISTEN_ADDR", "")
		cfg := LoadFromEnv()
		if cfg.CollectorSource != "fixture" {
			t.Errorf("got %q, want fixture", cfg.CollectorSource)
		}
	})

	t.Run("infers pcap from pcap path", func(t *testing.T) {
		t.Setenv("SENTINEL_FIXTURE_SCENARIO", "")
		t.Setenv("SENTINEL_PCAP_PATH", "captures/traffic.pcap")
		t.Setenv("SENTINEL_FLOW_PATH", "")
		t.Setenv("SENTINEL_NETFLOW_LISTEN_ADDR", "")
		cfg := LoadFromEnv()
		if cfg.CollectorSource != "pcap" {
			t.Errorf("got %q, want pcap", cfg.CollectorSource)
		}
	})

	t.Run("infers flow from flow path", func(t *testing.T) {
		t.Setenv("SENTINEL_FIXTURE_SCENARIO", "")
		t.Setenv("SENTINEL_PCAP_PATH", "")
		t.Setenv("SENTINEL_FLOW_PATH", "logs/flows.json")
		t.Setenv("SENTINEL_FLOW_FORMAT", "json")
		t.Setenv("SENTINEL_NETFLOW_LISTEN_ADDR", "")
		cfg := LoadFromEnv()
		if cfg.CollectorSource != "flow" {
			t.Errorf("got %q, want flow", cfg.CollectorSource)
		}
		if cfg.FlowFormat != "json" {
			t.Errorf("got FlowFormat %q, want json", cfg.FlowFormat)
		}
	})

	t.Run("infers netflow from listen addr", func(t *testing.T) {
		t.Setenv("SENTINEL_FIXTURE_SCENARIO", "")
		t.Setenv("SENTINEL_PCAP_PATH", "")
		t.Setenv("SENTINEL_FLOW_PATH", "")
		t.Setenv("SENTINEL_NETFLOW_LISTEN_ADDR", ":2055")
		cfg := LoadFromEnv()
		if cfg.CollectorSource != "netflow" {
			t.Errorf("got %q, want netflow", cfg.CollectorSource)
		}
	})

	t.Run("explicit source overrides inference", func(t *testing.T) {
		t.Setenv("SENTINEL_COLLECTOR_SOURCE", "none")
		t.Setenv("SENTINEL_FIXTURE_SCENARIO", "volume-spike")
		cfg := LoadFromEnv()
		if cfg.CollectorSource != "none" {
			t.Errorf("got %q, want none", cfg.CollectorSource)
		}
	})
}

func TestConfig_Validate(t *testing.T) {
	tests := []struct {
		name        string
		cfg         Config
		wantErr     bool
		errContains string
	}{
		{
			name:    "empty config is valid",
			cfg:     Config{},
			wantErr: false,
		},
		{
			name: "valid fixture config",
			cfg: Config{
				CollectorSource: "fixture",
				FixtureScenario: "volume-spike",
			},
			wantErr: false,
		},
		{
			name: "valid pcap config",
			cfg: Config{
				CollectorSource: "pcap",
				PCAPPath:        "traffic.pcap",
			},
			wantErr: false,
		},
		{
			name: "valid pcap stream config",
			cfg: Config{
				CollectorSource: "pcap",
				PCAPPath:        "traffic.pcap",
				PCAPStream:      true,
			},
			wantErr: false,
		},
		{
			name: "valid flow config auto format",
			cfg: Config{
				CollectorSource: "flow",
				FlowPath:        "traffic.json",
				FlowFormat:      "auto",
			},
			wantErr: false,
		},
		{
			name: "valid flow config specific format",
			cfg: Config{
				CollectorSource: "flow",
				FlowPath:        "traffic.netflow",
				FlowFormat:      "netflow5",
			},
			wantErr: false,
		},
		{
			name: "valid netflow config",
			cfg: Config{
				CollectorSource:   "netflow",
				NetFlowListenAddr: ":2055",
			},
			wantErr: false,
		},
		{
			name: "valid flow config with netflow listen addr",
			cfg: Config{
				CollectorSource:   "flow",
				NetFlowListenAddr: "127.0.0.1:2055",
			},
			wantErr: false,
		},
		{
			name: "netflow missing listen addr",
			cfg: Config{
				CollectorSource:   "netflow",
				NetFlowListenAddr: "",
			},
			wantErr:     true,
			errContains: "netflow collector source requires SENTINEL_NETFLOW_LISTEN_ADDR",
		},
		{
			name: "netflow conflicting with pcap",
			cfg: Config{
				CollectorSource:   "netflow",
				NetFlowListenAddr: ":2055",
				PCAPPath:          "capture.pcap",
			},
			wantErr:     true,
			errContains: "SENTINEL_PCAP_PATH cannot be set when collector source is netflow",
		},
		{
			name: "flow conflicting with both path and listen addr",
			cfg: Config{
				CollectorSource:   "flow",
				FlowPath:          "flows.json",
				NetFlowListenAddr: ":2055",
			},
			wantErr:     true,
			errContains: "cannot set both SENTINEL_FLOW_PATH and SENTINEL_NETFLOW_LISTEN_ADDR",
		},
		{
			name: "invalid netflow listen address format",
			cfg: Config{
				CollectorSource:   "netflow",
				NetFlowListenAddr: "invalid-address",
			},
			wantErr:     true,
			errContains: "invalid SENTINEL_NETFLOW_LISTEN_ADDR",
		},
		{
			name: "negative stream flush interval",
			cfg: Config{
				CollectorSource:     "netflow",
				NetFlowListenAddr:   ":2055",
				StreamFlushInterval: -1 * time.Second,
			},
			wantErr:     true,
			errContains: "stream flush interval must be positive",
		},
		{
			name: "valid alert config with webhook",
			cfg: Config{
				AlertWebhookURL: "https://hooks.slack.com/services/xxx",
				AlertMinRisk:    "high",
			},
			wantErr: false,
		},
		{
			name: "invalid alert min risk",
			cfg: Config{
				AlertMinRisk: "super-critical",
			},
			wantErr:     true,
			errContains: "unsupported alert minimum risk",
		},
		{
			name: "invalid alert webhook scheme",
			cfg: Config{
				AlertWebhookURL: "ftp://example.com/webhook",
			},
			wantErr:     true,
			errContains: "must use http or https scheme",
		},
		{
			name: "fixture missing scenario",
			cfg: Config{
				CollectorSource: "fixture",
				FixtureScenario: "",
			},
			wantErr:     true,
			errContains: "fixture collector source requires SENTINEL_FIXTURE_SCENARIO",
		},
		{
			name: "fixture unknown scenario",
			cfg: Config{
				CollectorSource: "fixture",
				FixtureScenario: "non-existent-scenario",
			},
			wantErr:     true,
			errContains: "unknown fixture scenario",
		},
		{
			name: "pcap missing path",
			cfg: Config{
				CollectorSource: "pcap",
				PCAPPath:        "",
			},
			wantErr:     true,
			errContains: "pcap collector source requires SENTINEL_PCAP_PATH",
		},
		{
			name: "flow missing path",
			cfg: Config{
				CollectorSource: "flow",
				FlowPath:        "",
			},
			wantErr:     true,
			errContains: "flow collector source requires SENTINEL_FLOW_PATH",
		},
		{
			name: "flow invalid format",
			cfg: Config{
				CollectorSource: "flow",
				FlowPath:        "traffic.log",
				FlowFormat:      "yaml",
			},
			wantErr:     true,
			errContains: "unsupported flow format",
		},
		{
			name: "invalid combination: fixture with pcap path",
			cfg: Config{
				CollectorSource: "fixture",
				FixtureScenario: "volume-spike",
				PCAPPath:        "traffic.pcap",
			},
			wantErr:     true,
			errContains: "SENTINEL_PCAP_PATH cannot be set when collector source is fixture",
		},
		{
			name: "invalid combination: pcap with fixture scenario",
			cfg: Config{
				CollectorSource: "pcap",
				PCAPPath:        "traffic.pcap",
				FixtureScenario: "volume-spike",
			},
			wantErr:     true,
			errContains: "SENTINEL_FIXTURE_SCENARIO cannot be set when collector source is pcap",
		},
		{
			name: "invalid combination: pcap with flow path",
			cfg: Config{
				CollectorSource: "pcap",
				PCAPPath:        "traffic.pcap",
				FlowPath:        "flow.json",
			},
			wantErr:     true,
			errContains: "SENTINEL_FLOW_PATH cannot be set when collector source is pcap",
		},
		{
			name: "invalid combination: flow with pcap path",
			cfg: Config{
				CollectorSource: "flow",
				FlowPath:        "flow.json",
				PCAPPath:        "traffic.pcap",
			},
			wantErr:     true,
			errContains: "SENTINEL_PCAP_PATH cannot be set when collector source is flow",
		},
		{
			name: "conflicting sources without explicit collector source",
			cfg: Config{
				FixtureScenario: "volume-spike",
				PCAPPath:        "traffic.pcap",
			},
			wantErr:     true,
			errContains: "conflicting collector configurations",
		},
		{
			name: "source none with configured path",
			cfg: Config{
				CollectorSource: "none",
				PCAPPath:        "traffic.pcap",
			},
			wantErr:     true,
			errContains: "collector source is none",
		},
		{
			name: "auth enabled without token",
			cfg: Config{
				AuthEnabled: true,
				AuthToken:   "",
			},
			wantErr:     true,
			errContains: "SENTINEL_AUTH_TOKEN is required when authentication is enabled",
		},
		{
			name: "auth enabled with whitespace token",
			cfg: Config{
				AuthEnabled: true,
				AuthToken:   "   ",
			},
			wantErr:     true,
			errContains: "SENTINEL_AUTH_TOKEN is required when authentication is enabled",
		},
		{
			name: "auth enabled with valid token",
			cfg: Config{
				AuthEnabled: true,
				AuthToken:   "valid-secret-token",
			},
			wantErr: false,
		},
		{
			name: "auth disabled with token",
			cfg: Config{
				AuthEnabled: false,
				AuthToken:   "any-token",
			},
			wantErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				if !strings.Contains(err.Error(), tc.errContains) {
					t.Fatalf("expected error containing %q, got: %v", tc.errContains, err)
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			}
		})
	}
}
