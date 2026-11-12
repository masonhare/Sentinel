package health

import (
        "net/url"
        "strings"
        "time"
)

type CollectionDiagnostics struct {
	SocketDropsAvailable bool    `json:"socketDropsAvailable"`
	SocketDrops          uint64  `json:"socketDrops"`
	SocketDropSource     string  `json:"socketDropSource,omitempty"`
	Available            bool    `json:"available"`
	Running              bool    `json:"running"`
	Unit                 string  `json:"unit"`
	Ingested             uint64  `json:"ingested"`
	CapacityRejections   uint64  `json:"capacityRejections"`
	BufferRetries        uint64  `json:"bufferRetries"`
	DroppedRecords       uint64  `json:"droppedRecords"`
	FlushFailures        uint64  `json:"flushFailures"`
	BufferEntries        int     `json:"bufferEntries"`
	BufferCapacity       int     `json:"bufferCapacity"`
	BufferUtilization    float64 `json:"bufferUtilizationPercent"`
	FlushInterval        string  `json:"flushInterval"`
	DriverDropsAvailable bool    `json:"driverDropsAvailable"`
	SupervisorRunning    bool    `json:"supervisorRunning,omitempty"`
	SupervisorHealthy    bool    `json:"supervisorHealthy,omitempty"`
	HeartbeatsEmitted    uint64  `json:"heartbeatsEmitted,omitempty"`
	Note                 string  `json:"note"`
}
type StorageDiagnostics struct {
	Mode             string           `json:"mode"`
	DatabaseBytes    int64            `json:"databaseBytes"`
	WALBytes         int64            `json:"walBytes"`
	Rows             map[string]int64 `json:"rows"`
	OpenConnections  int              `json:"openConnections"`
	InUseConnections int              `json:"inUseConnections"`
	WaitCount        int64            `json:"connectionWaitCount"`
	WaitSeconds      float64          `json:"connectionWaitSeconds"`
	FreelistPages    int64            `json:"freelistPages,omitempty"`
	VacuumStatus     string           `json:"vacuumStatus,omitempty"`
	RetentionDays    int              `json:"retentionDays,omitempty"`
	RetentionStatus  string           `json:"retentionStatus,omitempty"`
}
type DispatcherDiagnostics struct {
	Simulated          bool      `json:"simulated,omitempty"`
	CooldownSuppressed uint64    `json:"cooldownSuppressed,omitempty"`
	LastError          string    `json:"lastError,omitempty"`
	Queued             uint64    `json:"alertsQueued"`
	WebhookAttempts    uint64    `json:"webhookAttempts"`
	Delivered          uint64    `json:"webhookDelivered"`
	Failed             uint64    `json:"webhookFailed"`
	LastAttempt        time.Time `json:"lastAttemptAt,omitempty"`
	LastDelivery       time.Time `json:"lastDeliveryAt,omitempty"`
	LastLatencyMS      float64   `json:"lastAttemptLatencyMs"`
	TargetURL          string    `json:"targetUrl,omitempty"`
}
type Diagnostics struct {
	StartedAt     time.Time             `json:"startedAt"`
	CheckedAt     time.Time             `json:"checkedAt"`
	UptimeSeconds float64               `json:"uptimeSeconds"`
	Collection    CollectionDiagnostics `json:"collection"`
	Storage       StorageDiagnostics    `json:"storage"`
	Dispatcher    DispatcherDiagnostics `json:"dispatcher"`
	Errors        []string              `json:"errors"`
}

const redacted = "REDACTED"

var secretWords = []string{"token", "secret", "key", "auth", "sig", "password"}

func SanitizeURL(raw string) string {
        raw = strings.TrimSpace(raw)
        if raw == "" {
                return ""
        }
        u, err := url.Parse(raw)
        if err != nil || u.Host == "" {
                return redacted
        }

        if u.User != nil {
                u.User = url.User(redacted)
        }

        parts := strings.Split(u.Path, "/")
        for i, part := range parts {
                if part == "services" || part == "webhooks" {
                        if i+1 < len(parts) {
                                parts = append(parts[:i+1], redacted)
                        }
                        break
                }
        }
        u.Path = strings.Join(parts, "/")

        q := u.Query()
        for name := range q {
                lower := strings.ToLower(name)
                for _, word := range secretWords {
                        if strings.Contains(lower, word) {
                                q.Set(name, redacted)
                                break
                        }
                }
        }
        u.RawQuery = q.Encode()
        u.Fragment = ""
        return u.String()
}
