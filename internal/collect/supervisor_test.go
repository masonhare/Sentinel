package collect

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/health"
)

type mockMonitoredCollector struct {
	diag health.CollectionDiagnostics
}

func (m *mockMonitoredCollector) CollectionDiagnostics() health.CollectionDiagnostics {
	return m.diag
}

type mockEmitter struct {
	mu         sync.Mutex
	heartbeats []time.Time
	runIDs     []string
	err        error
}

func (m *mockEmitter) Heartbeat(ctx context.Context, runID string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.heartbeats = append(m.heartbeats, now)
	m.runIDs = append(m.runIDs, runID)
	return nil
}

func (m *mockEmitter) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.heartbeats)
}

func TestSupervisorHeartbeatActivePCAPStreaming(t *testing.T) {
	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()

	col, err := NewStreamingPacketCollector(
		WithStreamingReader(pr),
		WithStreamingInterval(time.Hour),
		WithStreamingFlush(func(ctx context.Context, obs []core.Observation) error { return nil }),
	)
	if err != nil {
		t.Fatalf("failed to create streaming packet collector: %v", err)
	}
	defer col.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := col.StartStreaming(ctx); err != nil {
		t.Fatalf("failed to start packet streaming: %v", err)
	}

	// Write global PCAP header so streaming reader initializes
	hdr := buildSyntheticPCAP(binary.BigEndian, false, linkTypeEthernet, nil, nil)
	if _, err := pw.Write(hdr); err != nil {
		t.Fatalf("failed to write PCAP header: %v", err)
	}

	emitter := &mockEmitter{}
	sup, err := NewSupervisor(
		WithSupervisorCollector(col),
		WithSupervisorEmitter(emitter),
		WithSupervisorInterval(15*time.Millisecond),
		WithSupervisorRunID("test-run-pcap"),
	)
	if err != nil {
		t.Fatalf("failed to create supervisor: %v", err)
	}
	defer sup.Close()

	if err := sup.Start(ctx); err != nil {
		t.Fatalf("failed to start supervisor: %v", err)
	}

	// Wait for at least 2 heartbeats
	time.Sleep(60 * time.Millisecond)

	if count := emitter.count(); count < 2 {
		t.Fatalf("expected at least 2 heartbeats, got %d", count)
	}

	if sup.HeartbeatsEmitted() < 2 {
		t.Fatalf("expected supervisor count >= 2, got %d", sup.HeartbeatsEmitted())
	}

	status := sup.Status()
	if !status.Running || !status.Healthy || status.Paused {
		t.Fatalf("unexpected supervisor status: %+v", status)
	}
	if status.RunID != "test-run-pcap" {
		t.Fatalf("unexpected runID: %s", status.RunID)
	}
}

func TestSupervisorRecoveryUponPipelinePause(t *testing.T) {
	col := &mockMonitoredCollector{
		diag: health.CollectionDiagnostics{
			Ingested: 100,
			Running:  true,
		},
	}
	emitter := &mockEmitter{}

	sup, err := NewSupervisor(
		WithSupervisorCollector(col),
		WithSupervisorEmitter(emitter),
		WithSupervisorInterval(10*time.Millisecond),
		WithSupervisorRunID("pause-test"),
	)
	if err != nil {
		t.Fatalf("NewSupervisor failed: %v", err)
	}
	defer sup.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := sup.Start(ctx); err != nil {
		t.Fatalf("sup.Start failed: %v", err)
	}

	time.Sleep(30 * time.Millisecond)
	countBeforePause := emitter.count()
	if countBeforePause == 0 {
		t.Fatal("expected heartbeats before pause")
	}

	// Pause supervisor
	sup.Pause()
	if !sup.IsPaused() {
		t.Fatal("expected supervisor to be paused")
	}
	if sup.Pauses() != 1 {
		t.Fatalf("expected 1 pause, got %d", sup.Pauses())
	}

	// While paused, heartbeats must NOT increase
	countAtPause := emitter.count()
	time.Sleep(40 * time.Millisecond)
	if c := emitter.count(); c != countAtPause {
		t.Fatalf("expected heartbeats to remain %d while paused, got %d", countAtPause, c)
	}

	// EmitOnce should be a no-op when paused
	_ = sup.EmitOnce(ctx)
	if c := emitter.count(); c != countAtPause {
		t.Fatalf("expected EmitOnce to be no-op while paused, got %d vs %d", c, countAtPause)
	}

	// Resume supervisor
	sup.Resume()
	if sup.IsPaused() {
		t.Fatal("expected supervisor to be resumed")
	}
	if sup.Resumptions() != 1 {
		t.Fatalf("expected 1 resumption, got %d", sup.Resumptions())
	}

	// Wait for heartbeats to resume
	time.Sleep(40 * time.Millisecond)
	if c := emitter.count(); c <= countAtPause {
		t.Fatalf("expected heartbeats to resume after unpause, before=%d, after=%d", countAtPause, c)
	}
}

func TestSupervisorTelemetrySeparation(t *testing.T) {
	// Verify StreamingBuffer tracks capacity rejections, buffer retries, and dropped records independently
	buf := NewStreamingBuffer(1)
	obs1 := core.Observation{DeviceID: "dev1", Destination: "dest1", Protocol: "tcp", ObservedAt: time.Now()}
	obs2 := core.Observation{DeviceID: "dev1", Destination: "dest2", Protocol: "tcp", ObservedAt: time.Now()}

	if !buf.Add(obs1) {
		t.Fatal("first Add should succeed")
	}

	// Buffer is saturated: second Add fails (CapacityRejection)
	if buf.Add(obs2) {
		t.Fatal("second Add should fail capacity ceiling")
	}

	diag := buf.diagnostics(time.Second)
	if diag.CapacityRejections != 1 || diag.BufferRetries != 0 || diag.DroppedRecords != 0 {
		t.Fatalf("expected 1 capacity rejection and 0 retries/drops, got %+v", diag)
	}

	// Flush/drain buffer and record successful retry
	buf.Drain()
	buf.RecordRetry()
	if !buf.Add(obs2) {
		t.Fatal("Add after drain should succeed")
	}

	diag = buf.diagnostics(time.Second)
	if diag.CapacityRejections != 1 || diag.BufferRetries != 1 || diag.DroppedRecords != 0 {
		t.Fatalf("expected 1 capacity rejection and 1 retry and 0 drops, got %+v", diag)
	}

	// Discard an observation permanently
	buf.Discard()
	diag = buf.diagnostics(time.Second)
	if diag.DroppedRecords != 1 || diag.BufferRetries != 1 || diag.CapacityRejections != 1 {
		t.Fatalf("expected 1 drop, 1 retry, 1 rejection, got %+v", diag)
	}

	// Verify StreamingPacketCollector accessors
	collector, err := NewStreamingPacketCollector(
		WithStreamingInterval(time.Hour),
		WithStreamingFlush(func(ctx context.Context, obs []core.Observation) error { return nil }),
	)
	if err != nil {
		t.Fatalf("NewStreamingPacketCollector failed: %v", err)
	}
	defer collector.Close()

	if collector.BufferRetries() != 0 || collector.DroppedRecords() != 0 || collector.CapacityRejections() != 0 {
		t.Fatalf("initial collector telemetry should be zero, got retries=%d drops=%d rejections=%d",
			collector.BufferRetries(), collector.DroppedRecords(), collector.CapacityRejections())
	}
}

func TestSupervisorNetFlowMonitoring(t *testing.T) {
	listener, err := NewNetFlowListener("127.0.0.1:0",
		WithNetFlowInterval(time.Hour),
		WithNetFlowFlush(func(ctx context.Context, obs []core.Observation) error { return nil }),
	)
	if err != nil {
		t.Fatalf("NewNetFlowListener failed: %v", err)
	}
	defer listener.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := listener.StartStreaming(ctx); err != nil {
		t.Fatalf("failed to start netflow streaming: %v", err)
	}

	// Verify NetFlowListener implements MonitoredCollector
	var mon MonitoredCollector = listener
	diag := mon.CollectionDiagnostics()
	if diag.Unit != "flow_records" {
		t.Fatalf("expected unit flow_records, got %s", diag.Unit)
	}

	if listener.BufferRetries() != 0 || listener.DroppedRecords() != 0 || listener.CapacityRejections() != 0 {
		t.Fatalf("initial listener telemetry should be zero")
	}

	emitter := &mockEmitter{}
	sup, err := NewSupervisor(
		WithSupervisorCollector(listener),
		WithSupervisorEmitter(emitter),
		WithSupervisorInterval(10*time.Millisecond),
		WithSupervisorRunID("netflow-edge"),
	)
	if err != nil {
		t.Fatalf("NewSupervisor failed: %v", err)
	}
	defer sup.Close()

	if err := sup.Start(ctx); err != nil {
		t.Fatalf("sup.Start failed: %v", err)
	}

	time.Sleep(40 * time.Millisecond)
	if emitter.count() == 0 {
		t.Fatal("expected NetFlow supervisor heartbeats")
	}
}

func TestSupervisorHTTPHeartbeater(t *testing.T) {
	var receivedToken string
	var receivedBody map[string]string
	var requestCount int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requestCount, 1)
		receivedToken = r.Header.Get("X-Sentinel-Capture")
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "invalid content type", http.StatusUnsupportedMediaType)
			return
		}
		bodyBytes, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(bodyBytes, &receivedBody)

		if receivedToken != "valid-edge-token" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok": true}`))
	}))
	defer server.Close()

	emitter := NewHTTPHeartbeatEmitter(server.URL, "valid-edge-token", "", nil)

	ctx := context.Background()
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	if err := emitter.Heartbeat(ctx, "edge-appliance-42", now); err != nil {
		t.Fatalf("Heartbeat failed: %v", err)
	}

	if atomic.LoadInt32(&requestCount) != 1 {
		t.Fatalf("expected 1 HTTP request, got %d", requestCount)
	}
	if receivedToken != "valid-edge-token" {
		t.Fatalf("expected token valid-edge-token, got %s", receivedToken)
	}
	if receivedBody["runId"] != "edge-appliance-42" {
		t.Fatalf("expected runId edge-appliance-42, got %+v", receivedBody)
	}

	// Test forbidden token
	invalidEmitter := NewHTTPHeartbeatEmitter(server.URL, "bad-token", "", nil)
	if err := invalidEmitter.Heartbeat(ctx, "edge-appliance-42", now); err == nil {
		t.Fatal("expected error with invalid token, got nil")
	}
}

func TestSupervisorOptionsAndValidation(t *testing.T) {
	// Missing collector
	if _, err := NewSupervisor(WithSupervisorEmitter(&mockEmitter{})); err == nil {
		t.Fatal("expected error when collector is nil")
	}

	// Missing emitter
	col := &mockMonitoredCollector{}
	if _, err := NewSupervisor(WithSupervisorCollector(col)); err == nil {
		t.Fatal("expected error when emitter is nil")
	}

	// Health check failure suppresses heartbeat
	emitter := &mockEmitter{}
	sup, err := NewSupervisor(
		WithSupervisorCollector(col),
		WithSupervisorEmitter(emitter),
		WithSupervisorInterval(10*time.Millisecond),
		WithSupervisorHealthCheck(func() bool {
			return false
		}),
	)
	if err != nil {
		t.Fatalf("NewSupervisor failed: %v", err)
	}
	defer sup.Close()

	ctx := context.Background()
	_ = sup.EmitOnce(ctx)

	if emitter.count() != 0 {
		t.Fatalf("expected 0 heartbeats when unhealthy, got %d", emitter.count())
	}
	if sup.IsHealthy() {
		t.Fatal("expected supervisor to be marked unhealthy")
	}
}
