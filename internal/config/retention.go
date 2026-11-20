package config

import (
	"os"
	"project-sentinel/internal/timeutil"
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
	d := timeutil.Duration(v, -1)
	if d <= 0 {
		return -1
	}
	return d
}
