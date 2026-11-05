package config

import (
	"testing"
	"time"
)

func TestDigestConfiguration(t *testing.T) {
	t.Setenv("SENTINEL_DIGEST_WEBHOOK_URL", "https://example.com/digest")
	t.Setenv("SENTINEL_DIGEST_INTERVAL", "")
	c := LoadFromEnv()
	if c.DigestInterval != 168*time.Hour {
		t.Fatal(c.DigestInterval)
	}
	if err := validateDigestConfig(c.DigestWebhookURL, c.DigestInterval); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"invalid", "0s", "-1h", "30s", "9000h"} {
		t.Setenv("SENTINEL_DIGEST_INTERVAL", bad)
		c = LoadFromEnv()
		if validateDigestConfig(c.DigestWebhookURL, c.DigestInterval) == nil {
			t.Fatal("accepted", bad)
		}
	}
}
