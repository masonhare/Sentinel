package health_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/health"
)

func TestCollectionDiagnosticsJSONSeparation(t *testing.T) {
	cd := health.CollectionDiagnostics{
		Available:            true,
		Running:              true,
		Unit:                 "attributed_packets",
		Ingested:             150,
		CapacityRejections:   12,
		BufferRetries:        8,
		DroppedRecords:       4,
		FlushFailures:        1,
		BufferEntries:        25,
		BufferCapacity:       100,
		BufferUtilization:    25.0,
		FlushInterval:        "10s",
		DriverDropsAvailable: false,
		SupervisorRunning:    true,
		SupervisorHealthy:    true,
		HeartbeatsEmitted:    42,
		Note:                 "Capacity rejections separated from dropped records.",
	}

	data, err := json.Marshal(cd)
	if err != nil {
		t.Fatalf("marshal CollectionDiagnostics: %v", err)
	}

	raw := string(data)
	expectedKeys := []string{
		`"capacityRejections":12`,
		`"bufferRetries":8`,
		`"droppedRecords":4`,
		`"ingested":150`,
		`"supervisorRunning":true`,
		`"supervisorHealthy":true`,
		`"heartbeatsEmitted":42`,
	}
	for _, key := range expectedKeys {
		if !strings.Contains(raw, key) {
			t.Errorf("expected marshaled JSON to contain %q, got: %s", key, raw)
		}
	}

	var parsed health.CollectionDiagnostics
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal CollectionDiagnostics: %v", err)
	}

	if parsed.CapacityRejections != 12 {
		t.Errorf("expected CapacityRejections=12, got %d", parsed.CapacityRejections)
	}
	if parsed.BufferRetries != 8 {
		t.Errorf("expected BufferRetries=8, got %d", parsed.BufferRetries)
	}
	if parsed.DroppedRecords != 4 {
		t.Errorf("expected DroppedRecords=4, got %d", parsed.DroppedRecords)
	}
	if parsed.Ingested != 150 {
		t.Errorf("expected Ingested=150, got %d", parsed.Ingested)
	}
	if !parsed.SupervisorRunning || !parsed.SupervisorHealthy || parsed.HeartbeatsEmitted != 42 {
		t.Errorf("supervisor status not parsed correctly: %+v", parsed)
	}
}

func TestDiagnosticsFullReportJSON(t *testing.T) {
	now := time.Now().UTC()
	diag := health.Diagnostics{
		StartedAt:     now.Add(-time.Hour),
		CheckedAt:     now,
		UptimeSeconds: 3600.0,
		Collection: health.CollectionDiagnostics{
			Available:          true,
			Running:            true,
			Unit:               "attributed_packets",
			Ingested:           5000,
			CapacityRejections: 10,
			BufferRetries:      10,
			DroppedRecords:     0,
		},
		Storage: health.StorageDiagnostics{
			Mode: "sqlite",
		},
		Dispatcher: health.DispatcherDiagnostics{
			Queued:    5,
			Delivered: 5,
		},
		Errors: []string{},
	}

	data, err := json.Marshal(diag)
	if err != nil {
		t.Fatalf("marshal Diagnostics: %v", err)
	}

	var parsed health.Diagnostics
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal Diagnostics: %v", err)
	}

	if parsed.Collection.BufferRetries != 10 {
		t.Errorf("expected BufferRetries=10, got %d", parsed.Collection.BufferRetries)
	}
	if parsed.Collection.CapacityRejections != 10 {
		t.Errorf("expected CapacityRejections=10, got %d", parsed.Collection.CapacityRejections)
	}
	if parsed.Collection.DroppedRecords != 0 {
		t.Errorf("expected DroppedRecords=0, got %d", parsed.Collection.DroppedRecords)
	}
}
