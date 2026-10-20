package httpapi

import (
	"project-sentinel/internal/learning"
	"testing"
	"time"
)

func TestPresenceRequiresFreshPositiveEvidence(t *testing.T) {
	now := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		id     learning.Identity
		status string
	}{
		{"cached identity is not online", learning.Identity{LastSeen: now, Checked: now}, "unknown"},
		{"source packet", learning.Identity{LastTrafficAt: now.Add(-time.Minute)}, "online"},
		{"discovery reply", learning.Identity{DiscoveredAt: now.Add(-5 * time.Minute)}, "online"},
		{"old history expires", learning.Identity{LastTrafficAt: now.Add(-7 * time.Minute)}, "inactive"},
		{"one miss does not establish offline", learning.Identity{LastTrafficAt: now.Add(-time.Hour), PresenceCheckedAt: now, PresenceMisses: 1}, "inactive"},
		{"repeated fresh failures", learning.Identity{DiscoveredAt: now.Add(-time.Hour), PresenceCheckedAt: now, PresenceMisses: 2}, "unreachable"},
		{"new packet overrides failures", learning.Identity{LastTrafficAt: now, PresenceCheckedAt: now.Add(-time.Minute), PresenceMisses: 3}, "online"},
		{"stale failures expire", learning.Identity{DiscoveredAt: now.Add(-time.Hour), PresenceCheckedAt: now.Add(-7 * time.Minute), PresenceMisses: 3}, "inactive"},
		{"future timestamp is not online", learning.Identity{LastTrafficAt: now.Add(time.Hour)}, "inactive"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, reason := devicePresence(tc.id, now)
			if status != tc.status || reason == "" {
				t.Fatalf("got %s: %s", status, reason)
			}
		})
	}
}
