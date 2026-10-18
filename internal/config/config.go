package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultServiceName   = "sentinel"
	defaultEnvironment   = "development"
	defaultPort          = 8080
	defaultTimeout       = 5 * time.Second
	DefaultAlertMinRisk  = "high"
	DefaultAlertTimeout  = 5 * time.Second
	DefaultAlertCooldown = 1 * time.Hour
)

const (
	SourceNone    = "none"
	SourceFixture = "fixture"
	SourcePCAP    = "pcap"
	SourceFlow    = "flow"
)

type Config struct {
	ServiceName      string
	Environment      string
	Port             int
	Timeout          time.Duration
	AnalysisInterval time.Duration
	DatabasePath     string
	FixtureScenario  string
	CORSOrigins      []string
	CollectorSource  string
	PCAPPath         string
	FlowPath         string
	FlowFormat       string
	LLMAPIKey        string
	LLMEndpoint      string
	LLMModel         string
	LLMTimeout       time.Duration
	AlertWebhookURL  string
	AlertMinRisk     string
	AlertTimeout     time.Duration
	AlertCooldown    time.Duration
}

// LoadFromEnv builds runtime configuration from SENTINEL_* environment variables.
func LoadFromEnv() Config {
	dbPath := os.Getenv("SENTINEL_DATABASE_PATH")
	if dbPath == "" {
		dbPath = os.Getenv("SENTINEL_DB_PATH")
	}

	fixture := os.Getenv("SENTINEL_FIXTURE_SCENARIO")
	if fixture == "" {
		fixture = os.Getenv("SENTINEL_FIXTURE")
	}

	pcapPath := os.Getenv("SENTINEL_PCAP_PATH")

	flowPath := os.Getenv("SENTINEL_FLOW_PATH")
	if flowPath == "" {
		flowPath = os.Getenv("SENTINEL_FLOW_LOG_PATH")
	}

	flowFormat := strings.ToLower(strings.TrimSpace(os.Getenv("SENTINEL_FLOW_FORMAT")))

	source := envString("SENTINEL_COLLECTOR_SOURCE", "")
	if source == "" {
		source = envString("SENTINEL_COLLECTOR", "")
	}
	source = strings.ToLower(strings.TrimSpace(source))
	if source == "" {
		hasFixture := strings.TrimSpace(fixture) != ""
		hasPCAP := strings.TrimSpace(pcapPath) != ""
		hasFlow := strings.TrimSpace(flowPath) != ""
		if hasFixture && !hasPCAP && !hasFlow {
			source = SourceFixture
		} else if hasPCAP && !hasFixture && !hasFlow {
			source = SourcePCAP
		} else if hasFlow && !hasFixture && !hasPCAP {
			source = SourceFlow
		}
	}

	alertWebhook := envString("SENTINEL_ALERT_WEBHOOK_URL", "")
	alertMinRisk := strings.ToLower(strings.TrimSpace(envString("SENTINEL_ALERT_MIN_RISK", DefaultAlertMinRisk)))
	alertTimeout := envDuration("SENTINEL_ALERT_TIMEOUT", DefaultAlertTimeout)
	alertCooldown := envDuration("SENTINEL_ALERT_COOLDOWN", DefaultAlertCooldown)

	return Config{
		ServiceName:      envString("SENTINEL_SERVICE_NAME", defaultServiceName),
		Environment:      envString("SENTINEL_ENV", defaultEnvironment),
		Port:             envInt("SENTINEL_PORT", defaultPort),
		Timeout:          envDuration("SENTINEL_TIMEOUT", defaultTimeout),
		AnalysisInterval: envDuration("SENTINEL_ANALYSIS_INTERVAL", 0),
		DatabasePath:     dbPath,
		FixtureScenario:  fixture,
		CORSOrigins:      corsOrigins(),
		CollectorSource:  source,
		PCAPPath:         pcapPath,
		FlowPath:         flowPath,
		FlowFormat:       flowFormat,
		LLMAPIKey:        strings.TrimSpace(os.Getenv("SENTINEL_LLM_API_KEY")),
		LLMEndpoint:      strings.TrimSpace(os.Getenv("SENTINEL_LLM_ENDPOINT")),
		LLMModel:         strings.TrimSpace(os.Getenv("SENTINEL_LLM_MODEL")),
		LLMTimeout:       envDuration("SENTINEL_LLM_TIMEOUT", 2*time.Second),
		AlertWebhookURL:  alertWebhook,
		AlertMinRisk:     alertMinRisk,
		AlertTimeout:     alertTimeout,
		AlertCooldown:    alertCooldown,
	}
}

// Validate checks for contradictory or invalid collector and runtime configuration.
func (c Config) Validate() error {
	source := strings.ToLower(strings.TrimSpace(c.CollectorSource))
	switch source {
	case "", SourceNone:
		var setSources []string
		if strings.TrimSpace(c.FixtureScenario) != "" {
			setSources = append(setSources, "fixture")
		}
		if strings.TrimSpace(c.PCAPPath) != "" {
			setSources = append(setSources, "pcap")
		}
		if strings.TrimSpace(c.FlowPath) != "" {
			setSources = append(setSources, "flow")
		}
		if len(setSources) > 1 {
			return fmt.Errorf("conflicting collector configurations: %s configured without explicit SENTINEL_COLLECTOR_SOURCE", strings.Join(setSources, ", "))
		}
		if source == SourceNone && len(setSources) > 0 {
			return fmt.Errorf("collector source is none but %s configured", strings.Join(setSources, ", "))
		}
	case SourceFixture:
		if strings.TrimSpace(c.FixtureScenario) == "" {
			return errors.New("fixture collector source requires SENTINEL_FIXTURE_SCENARIO")
		}
		if strings.TrimSpace(c.PCAPPath) != "" {
			return errors.New("SENTINEL_PCAP_PATH cannot be set when collector source is fixture")
		}
		if strings.TrimSpace(c.FlowPath) != "" {
			return errors.New("SENTINEL_FLOW_PATH cannot be set when collector source is fixture")
		}
		if !isValidFixtureScenario(c.FixtureScenario) {
			return fmt.Errorf("unknown fixture scenario %q", c.FixtureScenario)
		}
	case SourcePCAP:
		if strings.TrimSpace(c.PCAPPath) == "" {
			return errors.New("pcap collector source requires SENTINEL_PCAP_PATH")
		}
		if strings.TrimSpace(c.FixtureScenario) != "" {
			return errors.New("SENTINEL_FIXTURE_SCENARIO cannot be set when collector source is pcap")
		}
		if strings.TrimSpace(c.FlowPath) != "" {
			return errors.New("SENTINEL_FLOW_PATH cannot be set when collector source is pcap")
		}
	case SourceFlow:
		if strings.TrimSpace(c.FlowPath) == "" {
			return errors.New("flow collector source requires SENTINEL_FLOW_PATH")
		}
		if strings.TrimSpace(c.FixtureScenario) != "" {
			return errors.New("SENTINEL_FIXTURE_SCENARIO cannot be set when collector source is flow")
		}
		if strings.TrimSpace(c.PCAPPath) != "" {
			return errors.New("SENTINEL_PCAP_PATH cannot be set when collector source is flow")
		}
		if !isValidFlowFormat(c.FlowFormat) {
			return fmt.Errorf("unsupported flow format %q (must be auto, json, csv, or netflow5)", c.FlowFormat)
		}
	default:
		return fmt.Errorf("unsupported collector source %q (must be fixture, pcap, flow, or none)", c.CollectorSource)
	}

	if c.AlertMinRisk != "" && !isValidAlertMinRisk(c.AlertMinRisk) {
		return fmt.Errorf("unsupported alert minimum risk %q (must be low, medium, high, or critical)", c.AlertMinRisk)
	}
	if strings.TrimSpace(c.AlertWebhookURL) != "" {
		webhookURL := strings.TrimSpace(c.AlertWebhookURL)
		if !strings.HasPrefix(webhookURL, "http://") && !strings.HasPrefix(webhookURL, "https://") {
			return fmt.Errorf("alert webhook url %q must use http or https scheme", c.AlertWebhookURL)
		}
	}

	if strings.TrimSpace(c.LLMAPIKey) != "" {
		u, err := url.Parse(c.LLMEndpoint)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("SENTINEL_LLM_ENDPOINT must be a full HTTP(S) URL without credentials, query, or fragment")
		}
		if strings.TrimSpace(c.LLMModel) == "" {
			return errors.New("SENTINEL_LLM_MODEL is required when an LLM API key is configured")
		}
		if c.LLMTimeout < 0 {
			return errors.New("LLM timeout must be positive")
		}
	}
	return nil
}

func isValidAlertMinRisk(risk string) bool {
	switch strings.ToLower(strings.TrimSpace(risk)) {
	case "low", "medium", "high", "critical":
		return true
	default:
		return false
	}
}

func isValidFlowFormat(fmtStr string) bool {
	switch strings.ToLower(strings.TrimSpace(fmtStr)) {
	case "", "auto", "json", "csv", "netflow5", "netflow-v5", "netflow_v5", "netflow":
		return true
	default:
		return false
	}
}

func isValidFixtureScenario(name string) bool {
	switch strings.TrimSpace(name) {
	case "normal", "normal-network", "new-device", "volume-spike", "new-destination", "unusual-timing":
		return true
	default:
		return false
	}
}

func corsOrigins() []string {
	value := envString("SENTINEL_CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173")
	var origins []string
	for _, origin := range strings.Split(value, ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			origins = append(origins, origin)
		}
	}
	return origins
}

func envString(key string, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parsed, err := strconv.Atoi(value)
	// Invalid or non-positive numeric values are treated as missing config.
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func envDuration(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parsed, err := time.ParseDuration(value)
	// Timeouts must be valid Go durations such as "5s" or "250ms".
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
