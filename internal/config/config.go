package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"project-sentinel/internal/timeutil"
	"strconv"
	"strings"
	"time"
)

// Default operational settings for collection and notifications.
const (
	defaultServiceName = "sentinel"
	defaultEnvironment = "development"
	defaultPort        = 8080
	defaultTimeout     = 5 * time.Second
	// DefaultAlertMinRisk sets the default notification severity threshold.
	DefaultAlertMinRisk   = "medium"
	DefaultAlertTimeout   = 5 * time.Second
	DefaultAlertCooldown  = 1 * time.Hour
	DefaultStreamInterval = 10 * time.Second
)

// Collector source names accepted by runtime configuration.
const (
	// SourceNone selects an unconfigured observation source.
	SourceNone    = "none"
	SourceFixture = "fixture"
	SourcePCAP    = "pcap"
	SourceFlow    = "flow"
	SourceNetFlow = "netflow"
)

// Config holds settings used to initialize this package's service.
type Config struct {
	DemoMode            bool
	DigestWebhookURL    string
	DigestInterval      time.Duration
	RetentionDays       int
	RetentionInterval   time.Duration
	NetFlowExporterIP   string
	CaptureToken        string
	CaptureSupervisor   bool
	ServiceName         string
	Environment         string
	Port                int
	Timeout             time.Duration
	AnalysisInterval    time.Duration
	DatabasePath        string
	FixtureScenario     string
	CORSOrigins         []string
	CollectorSource     string
	PCAPPath            string
	PCAPStream          bool
	FlowPath            string
	FlowFormat          string
	NetFlowListenAddr   string
	StreamFlushInterval time.Duration
	StaticDir           string
	LLMAPIKey           string
	LLMEndpoint         string
	LLMModel            string
	LLMTimeout          time.Duration
	AlertWebhookURL     string
	AlertMinRisk        string
	AlertTimeout        time.Duration
	AlertCooldown       time.Duration
	AuthToken           string
	AuthEnabled         bool
	AuthRequireRead     bool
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
	pcapStream := envBool("SENTINEL_PCAP_STREAM", false)
	captureSupervisor := envBool("SENTINEL_CAPTURE_SUPERVISOR", false) || envBool("SENTINEL_EDGE_SUPERVISOR", false)

	flowPath := os.Getenv("SENTINEL_FLOW_PATH")
	if flowPath == "" {
		flowPath = os.Getenv("SENTINEL_FLOW_LOG_PATH")
	}

	flowFormat := strings.ToLower(strings.TrimSpace(os.Getenv("SENTINEL_FLOW_FORMAT")))
	netflowListen := strings.TrimSpace(os.Getenv("SENTINEL_NETFLOW_LISTEN_ADDR"))

	streamInterval := envDuration("SENTINEL_STREAM_FLUSH_INTERVAL", 0)
	if streamInterval == 0 {
		streamInterval = envDuration("SENTINEL_STREAM_INTERVAL", DefaultStreamInterval)
	}

	source := envString("SENTINEL_COLLECTOR_SOURCE", "")
	if source == "" {
		source = envString("SENTINEL_COLLECTOR", "")
	}
	source = strings.ToLower(strings.TrimSpace(source))
	if source == "" {
		hasFixture := strings.TrimSpace(fixture) != ""
		hasPCAP := strings.TrimSpace(pcapPath) != ""
		hasFlow := strings.TrimSpace(flowPath) != ""
		hasNetFlow := strings.TrimSpace(netflowListen) != ""

		count := 0
		if hasFixture {
			count++
		}
		if hasPCAP {
			count++
		}
		if hasFlow {
			count++
		}
		if hasNetFlow {
			count++
		}

		if count == 1 {
			if hasFixture {
				source = SourceFixture
			} else if hasPCAP {
				source = SourcePCAP
			} else if hasFlow {
				source = SourceFlow
			} else if hasNetFlow {
				source = SourceNetFlow
			}
		}
	}

	alertWebhook := envString("SENTINEL_ALERT_WEBHOOK_URL", "")
	alertMinRisk := strings.ToLower(strings.TrimSpace(envString("SENTINEL_ALERT_MIN_RISK", DefaultAlertMinRisk)))
	alertTimeout := envDuration("SENTINEL_ALERT_TIMEOUT", DefaultAlertTimeout)
	alertCooldown := envDuration("SENTINEL_ALERT_COOLDOWN", DefaultAlertCooldown)

	authEnabled := envBool("SENTINEL_AUTH_ENABLED", false)
	authToken := strings.TrimSpace(os.Getenv("SENTINEL_AUTH_TOKEN"))
	authRequireRead := envBool("SENTINEL_AUTH_REQUIRE_READ", false)

	return Config{
		DigestWebhookURL:    strings.TrimSpace(os.Getenv("SENTINEL_DIGEST_WEBHOOK_URL")),
		DigestInterval:      digestInterval(),
		RetentionDays:       retentionDays(),
		RetentionInterval:   retentionInterval(),
		NetFlowExporterIP:   os.Getenv("SENTINEL_NETFLOW_EXPORTER_IP"),
		CaptureToken:        os.Getenv("SENTINEL_CAPTURE_TOKEN"),
		CaptureSupervisor:   captureSupervisor,
		ServiceName:         envString("SENTINEL_SERVICE_NAME", defaultServiceName),
		Environment:         envString("SENTINEL_ENV", defaultEnvironment),
		Port:                envInt("SENTINEL_PORT", defaultPort),
		Timeout:             envDuration("SENTINEL_TIMEOUT", defaultTimeout),
		AnalysisInterval:    envDuration("SENTINEL_ANALYSIS_INTERVAL", 0),
		DatabasePath:        dbPath,
		FixtureScenario:     fixture,
		CORSOrigins:         corsOrigins(),
		CollectorSource:     source,
		PCAPPath:            pcapPath,
		PCAPStream:          pcapStream,
		FlowPath:            flowPath,
		FlowFormat:          flowFormat,
		NetFlowListenAddr:   netflowListen,
		StreamFlushInterval: streamInterval,
		StaticDir:           envString("SENTINEL_STATIC_DIR", ""),
		LLMAPIKey:           strings.TrimSpace(os.Getenv("SENTINEL_LLM_API_KEY")),
		LLMEndpoint:         strings.TrimSpace(os.Getenv("SENTINEL_LLM_ENDPOINT")),
		LLMModel:            strings.TrimSpace(os.Getenv("SENTINEL_LLM_MODEL")),
		LLMTimeout:          envDuration("SENTINEL_LLM_TIMEOUT", 2*time.Second),
		AlertWebhookURL:     alertWebhook,
		AlertMinRisk:        alertMinRisk,
		AlertTimeout:        alertTimeout,
		AlertCooldown:       alertCooldown,
		AuthToken:           authToken,
		AuthEnabled:         authEnabled,
		AuthRequireRead:     authRequireRead,
	}
}

// Validate checks for contradictory or invalid collector and runtime configuration.
func (c Config) Validate() error {
	if err := validateDigestConfig(c.DigestWebhookURL, c.DigestInterval); err != nil {
		return err
	}
	if c.RetentionDays < 0 || c.RetentionDays > 36500 || c.RetentionInterval < 0 {
		return errors.New("retention requires SENTINEL_RETENTION_DAYS between 0 and 36500 and a positive SENTINEL_RETENTION_INTERVAL")
	}
	if c.NetFlowExporterIP != "" {
		ip := net.ParseIP(c.NetFlowExporterIP)
		if ip == nil || ip.To4() == nil || ip.IsUnspecified() || ip.IsMulticast() {
			return errors.New("SENTINEL_NETFLOW_EXPORTER_IP must be an IPv4 exporter address")
		}
	}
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
		if strings.TrimSpace(c.NetFlowListenAddr) != "" {
			setSources = append(setSources, "netflow")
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
		if strings.TrimSpace(c.NetFlowListenAddr) != "" {
			return errors.New("SENTINEL_NETFLOW_LISTEN_ADDR cannot be set when collector source is fixture")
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
		if strings.TrimSpace(c.NetFlowListenAddr) != "" {
			return errors.New("SENTINEL_NETFLOW_LISTEN_ADDR cannot be set when collector source is pcap")
		}
	case SourceFlow:
		hasFlowPath := strings.TrimSpace(c.FlowPath) != ""
		hasNetFlowListen := strings.TrimSpace(c.NetFlowListenAddr) != ""
		if !hasFlowPath && !hasNetFlowListen {
			return errors.New("flow collector source requires SENTINEL_FLOW_PATH or SENTINEL_NETFLOW_LISTEN_ADDR")
		}
		if hasFlowPath && hasNetFlowListen {
			return errors.New("conflicting flow collector configuration: cannot set both SENTINEL_FLOW_PATH and SENTINEL_NETFLOW_LISTEN_ADDR")
		}
		if strings.TrimSpace(c.FixtureScenario) != "" {
			return errors.New("SENTINEL_FIXTURE_SCENARIO cannot be set when collector source is flow")
		}
		if strings.TrimSpace(c.PCAPPath) != "" {
			return errors.New("SENTINEL_PCAP_PATH cannot be set when collector source is flow")
		}
		if hasFlowPath && !isValidFlowFormat(c.FlowFormat) {
			return fmt.Errorf("unsupported flow format %q (must be auto, json, csv, or netflow5)", c.FlowFormat)
		}
	case SourceNetFlow:
		if strings.TrimSpace(c.NetFlowListenAddr) == "" {
			return errors.New("netflow collector source requires SENTINEL_NETFLOW_LISTEN_ADDR")
		}
		if strings.TrimSpace(c.FixtureScenario) != "" {
			return errors.New("SENTINEL_FIXTURE_SCENARIO cannot be set when collector source is netflow")
		}
		if strings.TrimSpace(c.PCAPPath) != "" {
			return errors.New("SENTINEL_PCAP_PATH cannot be set when collector source is netflow")
		}
		if strings.TrimSpace(c.FlowPath) != "" {
			return errors.New("SENTINEL_FLOW_PATH cannot be set when collector source is netflow")
		}
	default:
		return fmt.Errorf("unsupported collector source %q (must be fixture, pcap, flow, netflow, or none)", c.CollectorSource)
	}

	if strings.TrimSpace(c.NetFlowListenAddr) != "" {
		addr := strings.TrimSpace(c.NetFlowListenAddr)
		if _, _, err := net.SplitHostPort(addr); err != nil {
			// Check if only port like ":2055"
			if !strings.HasPrefix(addr, ":") {
				return fmt.Errorf("invalid SENTINEL_NETFLOW_LISTEN_ADDR %q (must be host:port or :port)", c.NetFlowListenAddr)
			}
		}
	}

	if c.StreamFlushInterval < 0 {
		return errors.New("stream flush interval must be positive")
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

	if c.AuthEnabled && strings.TrimSpace(c.AuthToken) == "" {
		return errors.New("SENTINEL_AUTH_TOKEN is required when authentication is enabled")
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

func envString(key, fallback string) string {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	return val
}

func envInt(key string, fallback int) int {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	n, err := strconv.Atoi(val)
	if err != nil {
		return fallback
	}
	return n
}

func envDuration(key string, fallback time.Duration) time.Duration {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	return timeutil.Duration(val, fallback)
}

func envBool(key string, fallback bool) bool {
	val := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if val == "" {
		return fallback
	}
	return val == "true" || val == "1" || val == "yes"
}

func corsOrigins() []string {
	origins := os.Getenv("SENTINEL_CORS_ORIGINS")
	if origins == "" {
		return []string{"http://localhost:5173", "http://127.0.0.1:5173"}
	}
	parts := strings.Split(origins, ",")
	var cleaned []string
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	return cleaned
}
