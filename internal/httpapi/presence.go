package httpapi

import (
	"project-sentinel/internal/learning"
	"time"
)

const presenceFreshness = 6 * time.Minute // Five-minute discovery cadence plus slack.

func devicePresence(id learning.Identity, now time.Time) (string, string) {
	recent := func(at time.Time) bool {
		return !at.IsZero() && !at.After(now.Add(5*time.Second)) && now.Sub(at) <= presenceFreshness
	}
	if recent(id.LastTrafficAt) {
		return "online", "Sent a captured packet within the last six minutes."
	}
	if recent(id.DiscoveredAt) {
		return "online", "Responded to local discovery within the last six minutes."
	}
	if id.PresenceMisses >= 2 && recent(id.PresenceCheckedAt) && id.PresenceCheckedAt.After(id.LastTrafficAt) && id.PresenceCheckedAt.After(id.DiscoveredAt) {
		return "unreachable", "No response in at least two discovery checks. The device may be asleep, disconnected or blocking probes; powered-off state is not established."
	}
	if !id.LastTrafficAt.IsZero() || !id.DiscoveredAt.IsZero() {
		return "inactive", "Previously seen, but no packet sent or discovery reply within six minutes. Current reachability is unverified."
	}
	return "unknown", "No recent source-packet or discovery-response evidence. Stored traffic, cached names and MAC associations do not establish current presence."
}

func presenceTime(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.UTC().Format(time.RFC3339Nano)
}
