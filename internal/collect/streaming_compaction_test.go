package collect

import (
	"fmt"
	"runtime"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func TestStreamingBuffer_CompactionAndSliceTruncation(t *testing.T) {
	buf := NewStreamingBuffer(5000)

	// Ingest a batch of observations simulating a burst
	now := time.Now().UTC()
	for i := 0; i < 1000; i++ {
		accepted := buf.Add(core.Observation{
			DeviceID:    fmt.Sprintf("dev-%d", i%10),
			Destination: fmt.Sprintf("dest-%d.example.com", i%50),
			Protocol:    "https",
			Bytes:       128,
			Connections: 1,
			ObservedAt:  now.Add(time.Duration(i) * time.Millisecond),
		})
		if !accepted {
			t.Fatalf("unexpected drop during burst at item %d", i)
		}
	}

	if buf.Len() == 0 {
		t.Fatal("expected buffer to contain aggregated entries")
	}

	// Drain active observations
	batch := buf.Drain()
	if len(batch) == 0 {
		t.Fatal("expected non-empty batch from Drain()")
	}

	// Verify slice capacity truncation: cap(batch) must match len(batch)
	if cap(batch) != len(batch) {
		t.Errorf("expected slice capacity to equal length (%d), got capacity %d", len(batch), cap(batch))
	}

	if buf.Len() != 0 {
		t.Fatalf("expected buffer to be empty after Drain, got %d", buf.Len())
	}

	// Simulate traffic lulls with consecutive idle flushes
	// First idle cycle increments idle counter
	idle1 := buf.Drain()
	if idle1 != nil {
		t.Errorf("expected nil batch on idle flush, got %d items", len(idle1))
	}

	// Second idle cycle triggers compaction
	idle2 := buf.Drain()
	if idle2 != nil {
		t.Errorf("expected nil batch on second idle flush, got %d items", len(idle2))
	}

	// Ingest again after lull to confirm no dropped records on resume
	resumedAccepted := buf.Add(core.Observation{
		DeviceID:    "dev-resumed",
		Destination: "api.example.com",
		Protocol:    "https",
		Bytes:       256,
		Connections: 1,
		ObservedAt:  time.Now().UTC(),
	})
	if !resumedAccepted {
		t.Fatal("expected observation to be accepted upon resume after lull")
	}

	if buf.Dropped() != 0 {
		t.Fatalf("expected 0 dropped records, got %d", buf.Dropped())
	}

	resumedBatch := buf.Drain()
	if len(resumedBatch) != 1 || resumedBatch[0].DeviceID != "dev-resumed" {
		t.Fatalf("unexpected drained batch on resume: %+v", resumedBatch)
	}
}

func TestStreamingBuffer_MemoryFootprintUnderLull(t *testing.T) {
	buf := NewStreamingBuffer(10000)

	// High traffic burst: allocate thousands of entries
	now := time.Now().UTC()
	for i := 0; i < 10000; i++ {
		buf.Add(core.Observation{
			DeviceID:    fmt.Sprintf("dev-%d", i%20),
			Destination: fmt.Sprintf("target-%d.domain.org", i),
			Protocol:    "https",
			Bytes:       1024,
			Connections: 1,
			ObservedAt:  now,
		})
	}

	// Drain buffer
	drained := buf.Drain()
	if len(drained) == 0 {
		t.Fatal("expected non-zero drained items")
	}

	// Trigger compaction
	buf.Compact()

	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	// Idle RSS / Alloc should be well under 35 MB
	allocMB := float64(memStats.Alloc) / (1024 * 1024)
	heapAllocMB := float64(memStats.HeapAlloc) / (1024 * 1024)
	t.Logf("Post-compaction memory: Alloc=%.2f MB, HeapAlloc=%.2f MB, Sys=%.2f MB",
		allocMB, heapAllocMB, float64(memStats.Sys)/(1024*1024))

	if allocMB > 35.0 {
		t.Errorf("expected idle memory to be under 35 MB, got %.2f MB", allocMB)
	}
}
