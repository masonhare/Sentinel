package collect

import (
	"project-sentinel/internal/core"
	"testing"
	"time"
)

func TestCollectionMetricsDoNotConfuseRejectionsWithLoss(t *testing.T) {
	b := NewStreamingBuffer(1)
	o := core.Observation{DeviceID: "a", Destination: "b", Protocol: "tcp", Connections: 1, Bytes: 1, ObservedAt: time.Now()}
	if !b.Add(o) {
		t.Fatal("first add")
	}
	o.Destination = "c"
	if b.Add(o) {
		t.Fatal("capacity")
	}
	d := b.diagnostics(time.Second)
	if d.Ingested != 1 || d.CapacityRejections != 1 || d.DroppedRecords != 0 || d.BufferUtilization != 100 {
		t.Fatal(d)
	}
	b.Drain()
	if !b.Add(o) {
		t.Fatal("retry")
	}
	d = b.diagnostics(time.Second)
	if d.Ingested != 2 || d.DroppedRecords != 0 {
		t.Fatal(d)
	}
	s, _ := NewStreamingPacketCollector()
	s.collector.activeBuffer.Store(b)
	d = s.CollectionDiagnostics()
	if d.Ingested != 2 || d.Unit != "attributed_packets" || d.DriverDropsAvailable {
		t.Fatal(d)
	}
	// The notification buffer is not the active packet aggregation buffer.
	if s.buffer.Len() != 0 {
		t.Fatal("wrong buffer")
	}
}
