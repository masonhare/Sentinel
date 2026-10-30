package config

import (
	"testing"
	"time"
)

func TestRetentionConfiguration(t *testing.T) {
	t.Setenv("SENTINEL_RETENTION_DAYS", "")
	t.Setenv("SENTINEL_RETENTION_INTERVAL", "")
	c := LoadFromEnv()
	if c.RetentionDays != 30 || c.RetentionInterval != 24*time.Hour {
		t.Fatal(c.RetentionDays, c.RetentionInterval)
	}
	for _, tc := range []struct {
		days, interval string
		bad            bool
	}{{"0", "1h", false}, {"7", "30m", false}, {"-1", "1h", true}, {"abc", "1h", true}, {"30", "garbage", true}, {"30", "0s", true}, {"99999999", "1h", true}} {
		t.Setenv("SENTINEL_RETENTION_DAYS", tc.days)
		t.Setenv("SENTINEL_RETENTION_INTERVAL", tc.interval)
		if err := LoadFromEnv().Validate(); (err != nil) != tc.bad {
			t.Fatalf("%+v: %v", tc, err)
		}
	}
}
