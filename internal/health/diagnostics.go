package health

import "time"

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
