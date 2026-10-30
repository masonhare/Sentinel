package config

import (
	"os"
	"strconv"
	"time"
)

func retentionDays() int {
	v := os.Getenv("SENTINEL_RETENTION_DAYS")
	if v == "" {
		return 30
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return -1
	}
	return n
}
func retentionInterval() time.Duration {
	v := os.Getenv("SENTINEL_RETENTION_INTERVAL")
	if v == "" {
		return 24 * time.Hour
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return -1
	}
	return d
}
