package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultServiceName = "sentinel"
	defaultEnvironment = "development"
	defaultPort        = 8080
	defaultTimeout     = 5 * time.Second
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

	return Config{
		ServiceName:      envString("SENTINEL_SERVICE_NAME", defaultServiceName),
		Environment:      envString("SENTINEL_ENV", defaultEnvironment),
		Port:             envInt("SENTINEL_PORT", defaultPort),
		Timeout:          envDuration("SENTINEL_TIMEOUT", defaultTimeout),
		AnalysisInterval: envDuration("SENTINEL_ANALYSIS_INTERVAL", 0),
		DatabasePath:     dbPath,
		FixtureScenario:  fixture,
		CORSOrigins:      corsOrigins(),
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
