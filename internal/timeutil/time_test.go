package timeutil

import (
	"testing"
	"time"
)

func TestTimestampPrecisionAndDurationFallback(t *testing.T) {
	at, err := ParseTimestamp("2026-11-20T12:30:00.123456789-08:00")
	if err != nil {
		t.Fatal(err)
	}
	if Timestamp(at) != "2026-11-20T20:30:00.123456789Z" {
		t.Fatal("precision or timezone lost", Timestamp(at))
	}
	if _, err = ParseTimestamp("2026-11-20T12:30:00"); err == nil {
		t.Fatal("timezone-free timestamp accepted as wire time")
	}
	for raw, want := range map[string]time.Duration{"": time.Second, "bad": time.Second, "250ms": 250 * time.Millisecond, "0s": 0, "-1s": -time.Second} {
		if got := Duration(raw, time.Second); got != want {
			t.Fatal(raw, got, want)
		}
	}
}
