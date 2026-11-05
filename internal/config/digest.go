package config

import (
	"errors"
	"net/url"
	"os"
	"time"
)

func digestInterval() time.Duration {
	raw := os.Getenv("SENTINEL_DIGEST_INTERVAL")
	if raw == "" {
		return 7 * 24 * time.Hour
	}
	interval, err := time.ParseDuration(raw)
	if err != nil {
		return -1
	}
	return interval
}

func validateDigestConfig(target string, interval time.Duration) error {
	if target == "" {
		return nil
	}
	u, err := url.Parse(target)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return errors.New("digest webhook must be an HTTP(S) URL without credentials or fragment")
	}
	if interval < time.Minute || interval > 366*24*time.Hour {
		return errors.New("digest interval must be between 1m and 366 days")
	}
	return nil
}
