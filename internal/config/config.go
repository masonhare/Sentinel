package config

import (
	"os"
	"strconv"
	"time"
)

const (
	defaultServiceName = "sentinel"
	defaultEnvironment = "development"
	defaultPort        = 8080
	defaultTimeout     = 5 * time.Second
)

type Config struct {
	ServiceName string
	Environment string
	Port        int
	Timeout     time.Duration
}

func LoadFromEnv() Config {
	return Config{
		ServiceName: envString("SENTINEL_SERVICE_NAME", defaultServiceName),
		Environment: envString("SENTINEL_ENV", defaultEnvironment),
		Port:        envInt("SENTINEL_PORT", defaultPort),
		Timeout:     envDuration("SENTINEL_TIMEOUT", defaultTimeout),
	}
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
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
