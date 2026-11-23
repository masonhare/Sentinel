package collect

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func TestStreamingPacketCollector_ContinuousChunks(t *testing.T) {
	pr, pw := io.Pipe()
	defer pr.Close()

	mapper := NewDeviceMapper()
	mapper.AddLocalSubnet("192.168.1.0/24")
	mapper.MapIP("192.168.1.50", "workstation-1")

	var mu sync.Mutex
	var flushedBatches [][]core.Observation

	flushFn := func(ctx context.Context, obs []core.Observation) error {
		mu.Lock()
		defer mu.Unlock()
		cp := make([]core.Observation, len(obs))
		copy(cp, obs)
		flushedBatches = append(flushedBatches, cp)
		return nil
	}

	collector, err := NewStreamingPacketCollector(
		WithStreamingReader(pr),
		WithStreamingDeviceMapper(mapper),
		WithStreamingInterval(50*time.Millisecond),
		WithStreamingFlush(flushFn),
	)
	if err != nil {
		t.Fatalf("NewStreamingPacketCollector failed: %v", err)
	}
	defer collector.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := collector.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// Write global PCAP header
	hdr := buildSyntheticPCAP(binary.BigEndian, false, linkTypeEthernet, nil, nil)
	if _, err := pw.Write(hdr); err != nil {
		t.Fatalf("Write header failed: %v", err)
	}

	pkt1 := makeEthernetIPv4TCP(net.ParseIP("192.168.1.50"), net.ParseIP("93.184.216.34"), 50000, 443, 100)
	pkt2 := makeEthernetIPv4TCP(net.ParseIP("192.168.1.50"), net.ParseIP("93.184.216.34"), 50001, 443, 200)

	// Helper to write single packet with PCAP record header
	writePkt := func(pkt []byte, ts time.Time) {
		var buf bytes.Buffer
		_ = binary.Write(&buf, binary.BigEndian, uint32(ts.Unix()))
		_ = binary.Write(&buf, binary.BigEndian, uint32(ts.Nanosecond()/1000))
		_ = binary.Write(&buf, binary.BigEndian, uint32(len(pkt)))
		_ = binary.Write(&buf, binary.BigEndian, uint32(len(pkt)))
		buf.Write(pkt)
		_, _ = pw.Write(buf.Bytes())
	}

	t0 := time.Date(2026, 9, 21, 10, 0, 0, 0, time.UTC)
	writePkt(pkt1, t0)

	// Wait for first interval to flush
	time.Sleep(120 * time.Millisecond)

	writePkt(pkt2, t0.Add(5*time.Second))

	// Close pipe to signal EOF
	_ = pw.Close()

	// Wait for collector to finish draining
	time.Sleep(120 * time.Millisecond)

	mu.Lock()
	totalBatches := len(flushedBatches)
	var totalObs []core.Observation
	for _, b := range flushedBatches {
		totalObs = append(totalObs, b...)
	}
	mu.Unlock()

	if totalBatches == 0 {
		t.Fatalf("expected at least 1 flushed batch, got %d", totalBatches)
	}
	if len(totalObs) == 0 {
		t.Fatalf("expected flushed observations, got 0")
	}

	// Verify attribution
	found := false
	for _, o := range totalObs {
		if o.DeviceID == "workstation-1" && o.Destination == "93.184.216.34" && o.Protocol == "https" {
			found = true
			if o.Bytes <= 0 || o.Connections <= 0 {
				t.Errorf("unexpected metrics in observation: %+v", o)
			}
		}
	}
	if !found {
		t.Errorf("expected observation for workstation-1, got: %+v", totalObs)
	}
}

func TestStreamingPacketCollector_GrowingCapture(t *testing.T) {
	tmpDir := t.TempDir()
	pcapFile := filepath.Join(tmpDir, "growing.pcap")

	pkt1 := makeEthernetIPv4UDP(net.ParseIP("192.168.1.99"), net.ParseIP("8.8.8.8"), 45000, 53, 64)
	t0 := time.Date(2026, 9, 21, 10, 0, 0, 0, time.UTC)

	// Write initial PCAP with header and 1 packet
	initData := buildSyntheticPCAP(binary.BigEndian, false, linkTypeEthernet, [][]byte{pkt1}, []time.Time{t0})
	if err := os.WriteFile(pcapFile, initData, 0644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	mapper := NewDeviceMapper()
	mapper.AddLocalSubnet("192.168.1.0/24")

	var mu sync.Mutex
	var flushedObs []core.Observation

	flushFn := func(ctx context.Context, obs []core.Observation) error {
		mu.Lock()
		defer mu.Unlock()
		flushedObs = append(flushedObs, obs...)
		return nil
	}

	collector, err := NewStreamingPacketCollector(
		WithStreamingPacketFile(pcapFile),
		WithStreamingDeviceMapper(mapper),
		WithStreamingInterval(50*time.Millisecond),
		WithStreamingTail(true),
		WithStreamingFlush(flushFn),
	)
	if err != nil {
		t.Fatalf("NewStreamingPacketCollector failed: %v", err)
	}
	defer collector.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := collector.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// Give collector a moment to read packet 1
	time.Sleep(100 * time.Millisecond)

	// Append packet 2 to the growing file
	f, err := os.OpenFile(pcapFile, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		t.Fatalf("OpenFile failed: %v", err)
	}
	pkt2 := makeEthernetIPv4UDP(net.ParseIP("192.168.1.99"), net.ParseIP("1.1.1.1"), 45001, 53, 64)
	var recBuf bytes.Buffer
	t1 := t0.Add(time.Second)
	_ = binary.Write(&recBuf, binary.BigEndian, uint32(t1.Unix()))
	_ = binary.Write(&recBuf, binary.BigEndian, uint32(t1.Nanosecond()/1000))
	_ = binary.Write(&recBuf, binary.BigEndian, uint32(len(pkt2)))
	_ = binary.Write(&recBuf, binary.BigEndian, uint32(len(pkt2)))
	recBuf.Write(pkt2)
	_, _ = f.Write(recBuf.Bytes())
	_ = f.Close()

	// Wait for tailing collector to pick up appended packet
	time.Sleep(150 * time.Millisecond)
	cancel()
	_ = collector.Close()

	mu.Lock()
	defer mu.Unlock()

	destinations := make(map[string]bool)
	for _, o := range flushedObs {
		destinations[o.Destination] = true
	}
	if !destinations["8.8.8.8"] {
		t.Errorf("missing initial destination 8.8.8.8: %+v", flushedObs)
	}
	if !destinations["1.1.1.1"] {
		t.Errorf("missing appended destination 1.1.1.1: %+v", flushedObs)
	}
}

func TestNetFlowListener_UDPIngestion(t *testing.T) {
	mapper := NewDeviceMapper()
	mapper.AddLocalSubnet("192.168.1.0/24")
	mapper.MapIP("192.168.1.200", "core-router")

	var mu sync.Mutex
	var collected []core.Observation

	flushFn := func(ctx context.Context, obs []core.Observation) error {
		mu.Lock()
		defer mu.Unlock()
		collected = append(collected, obs...)
		return nil
	}

	listener, err := NewNetFlowListener("127.0.0.1:0",
		WithNetFlowDeviceMapper(mapper),
		WithNetFlowInterval(50*time.Millisecond),
		WithNetFlowFlush(flushFn),
	)
	if err != nil {
		t.Fatalf("NewNetFlowListener failed: %v", err)
	}
	defer listener.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := listener.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	addr := listener.Addr()
	if addr == nil {
		t.Fatal("listener Addr() is nil")
	}

	// Send synthetic NetFlow v5 datagram over UDP
	udpConn, err := net.Dial("udp", addr.String())
	if err != nil {
		t.Fatalf("Dial UDP failed: %v", err)
	}
	defer udpConn.Close()

	records := []netFlowV5TestRecord{
		{
			srcIP:   net.ParseIP("192.168.1.200"),
			dstIP:   net.ParseIP("104.244.42.1"),
			packets: 5,
			octets:  2500,
			srcPort: 52000,
			dstPort: 443,
			proto:   protoTCP,
		},
		{
			srcIP:   net.ParseIP("192.168.1.200"),
			dstIP:   net.ParseIP("104.244.42.1"),
			packets: 3,
			octets:  1500,
			srcPort: 52001,
			dstPort: 443,
			proto:   protoTCP,
		},
	}

	packetData := buildNetFlowV5Packet(records)
	if _, err := udpConn.Write(packetData); err != nil {
		t.Fatalf("Write UDP datagram failed: %v", err)
	}

	// Wait for flush cadence
	time.Sleep(120 * time.Millisecond)

	mu.Lock()
	obsCount := len(collected)
	var finalObs []core.Observation
	if obsCount > 0 {
		finalObs = append([]core.Observation(nil), collected...)
	}
	mu.Unlock()

	if obsCount == 0 {
		t.Fatalf("expected NetFlow observations to be flushed, got 0")
	}

	// Because both records match (core-router, 104.244.42.1, https), they should aggregate
	var totalBytes int64
	var totalConns int
	for _, o := range finalObs {
		if o.DeviceID == "core-router" && o.Destination == "104.244.42.1" {
			totalBytes += o.Bytes
			totalConns += o.Connections
		}
	}
	if totalBytes != 4000 {
		t.Errorf("expected 4000 total aggregated bytes, got %d", totalBytes)
	}
	if totalConns != 8 {
		t.Errorf("expected 8 total aggregated connections, got %d", totalConns)
	}
}

func TestStreamingBuffer_CadenceAndUnboundedMemory(t *testing.T) {
	maxEntries := 3
	buf := NewStreamingBuffer(maxEntries)

	now := time.Now().UTC()

	// Add 3 unique conversations
	ok1 := buf.Add(core.Observation{DeviceID: "dev1", Destination: "dst1", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: now})
	ok2 := buf.Add(core.Observation{DeviceID: "dev2", Destination: "dst2", Protocol: "http", Bytes: 200, Connections: 1, ObservedAt: now})
	ok3 := buf.Add(core.Observation{DeviceID: "dev3", Destination: "dst3", Protocol: "dns", Bytes: 50, Connections: 1, ObservedAt: now})

	if !ok1 || !ok2 || !ok3 {
		t.Fatal("expected first 3 unique entries to fit in buffer")
	}
	if buf.Len() != 3 {
		t.Fatalf("expected buffer length 3, got %d", buf.Len())
	}

	// Adding to existing conversation key must succeed and aggregate without increasing map size
	okExisting := buf.Add(core.Observation{DeviceID: "dev1", Destination: "dst1", Protocol: "https", Bytes: 150, Connections: 2, ObservedAt: now.Add(time.Second)})
	if !okExisting {
		t.Fatal("expected adding to existing key to succeed")
	}
	if buf.Len() != 3 {
		t.Fatalf("expected buffer length to remain 3 after aggregating existing key, got %d", buf.Len())
	}

	// Adding a 4th unique key must return false to signal capacity reached
	ok4 := buf.Add(core.Observation{DeviceID: "dev4", Destination: "dst4", Protocol: "ssh", Bytes: 300, Connections: 1, ObservedAt: now})
	if ok4 {
		t.Fatal("expected 4th unique key to return false (buffer capacity reached)")
	}

	// Drain buffer
	drained := buf.Drain()
	if len(drained) != 3 {
		t.Fatalf("expected 3 drained observations, got %d", len(drained))
	}
	if buf.Len() != 0 {
		t.Fatalf("expected buffer to be empty after drain, got %d", buf.Len())
	}

	// Verify dev1 was properly aggregated
	for _, o := range drained {
		if o.DeviceID == "dev1" {
			if o.Bytes != 250 {
				t.Errorf("expected 250 bytes for dev1, got %d", o.Bytes)
			}
			if o.Connections != 3 {
				t.Errorf("expected 3 connections for dev1, got %d", o.Connections)
			}
		}
	}

	// Now that buffer is drained, adding new entries succeeds again
	okAfterDrain := buf.Add(core.Observation{DeviceID: "dev4", Destination: "dst4", Protocol: "ssh", Bytes: 300, Connections: 1, ObservedAt: now})
	if !okAfterDrain {
		t.Fatal("expected adding after drain to succeed")
	}
	if buf.Len() != 1 {
		t.Fatalf("expected buffer length 1 after drain, got %d", buf.Len())
	}
}

func TestStreaming_GracefulShutdownUnderLoad(t *testing.T) {
	listener, err := NewNetFlowListener("127.0.0.1:0",
		WithNetFlowInterval(20*time.Millisecond),
	)
	if err != nil {
		t.Fatalf("NewNetFlowListener failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	if err := listener.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	addr := listener.Addr()
	if addr == nil {
		t.Fatal("Addr() returned nil")
	}

	udpConn, err := net.Dial("udp", addr.String())
	if err != nil {
		t.Fatalf("Dial UDP failed: %v", err)
	}
	defer udpConn.Close()

	packetData := buildNetFlowV5Packet([]netFlowV5TestRecord{
		{
			srcIP:   net.ParseIP("192.168.1.10"),
			dstIP:   net.ParseIP("8.8.8.8"),
			packets: 1,
			octets:  100,
			srcPort: 50000,
			dstPort: 53,
			proto:   protoUDP,
		},
	})

	// Flood datagrams in a background goroutine
	stopFlood := make(chan struct{})
	go func() {
		for {
			select {
			case <-stopFlood:
				return
			default:
				_, _ = udpConn.Write(packetData)
				time.Sleep(2 * time.Millisecond)
			}
		}
	}()

	// Let some datagrams flow
	time.Sleep(50 * time.Millisecond)

	// Trigger graceful cancellation
	startShutdown := time.Now()
	cancel()
	_ = listener.Close()
	close(stopFlood)

	shutdownDuration := time.Since(startShutdown)
	if shutdownDuration > 2*time.Second {
		t.Errorf("shutdown took too long: %v (expected < 2s)", shutdownDuration)
	}

	// Verify listener is closed
	obs, err := listener.Collect(context.Background())
	if err != nil && err != ErrNoObservations {
		t.Errorf("unexpected Collect error after close: %v", err)
	}
	_ = obs
}

func TestPacketCollector_StreamDirectMethod(t *testing.T) {
	pr, pw := io.Pipe()
	collector := NewPacketCollector(nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var mu sync.Mutex
	var collected []core.Observation

	flushFn := func(ctx context.Context, obs []core.Observation) error {
		mu.Lock()
		defer mu.Unlock()
		collected = append(collected, obs...)
		return nil
	}

	streamDone := make(chan error, 1)
	go func() {
		streamDone <- collector.Stream(ctx, pr, 30*time.Millisecond, flushFn)
	}()

	hdr := buildSyntheticPCAP(binary.BigEndian, false, linkTypeEthernet, nil, nil)
	_, _ = pw.Write(hdr)

	pkt := makeEthernetIPv4TCP(net.ParseIP("192.168.1.77"), net.ParseIP("1.2.3.4"), 40000, 80, 50)
	var buf bytes.Buffer
	t0 := time.Now().UTC()
	_ = binary.Write(&buf, binary.BigEndian, uint32(t0.Unix()))
	_ = binary.Write(&buf, binary.BigEndian, uint32(0))
	_ = binary.Write(&buf, binary.BigEndian, uint32(len(pkt)))
	_ = binary.Write(&buf, binary.BigEndian, uint32(len(pkt)))
	buf.Write(pkt)
	_, _ = pw.Write(buf.Bytes())

	time.Sleep(60 * time.Millisecond)
	_ = pw.Close()

	select {
	case err := <-streamDone:
		if err != nil {
			t.Fatalf("Stream returned unexpected error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Stream did not finish after pipe closed")
	}

	mu.Lock()
	count := len(collected)
	mu.Unlock()

	if count == 0 {
		t.Fatalf("expected observations from Stream(), got 0")
	}
}

func TestFlowLogCollector_ListenUDPDirectMethod(t *testing.T) {
	collector := NewFlowLogCollector(nil)
	ctx, cancel := context.WithCancel(context.Background())

	var mu sync.Mutex
	var collected []core.Observation

	flushFn := func(ctx context.Context, obs []core.Observation) error {
		mu.Lock()
		defer mu.Unlock()
		collected = append(collected, obs...)
		return nil
	}

	errChan := make(chan error, 1)
	go func() {
		errChan <- collector.ListenUDP(ctx, "127.0.0.1:0", 50*time.Millisecond, flushFn)
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-errChan:
		if err != nil && err != context.Canceled {
			t.Fatalf("ListenUDP returned unexpected error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ListenUDP timed out on cancellation")
	}
}

func TestStreamingPacketCollector_StorageExhaustionBuffersObservations(t *testing.T) {
	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()

	mapper := NewDeviceMapper()
	mapper.AddLocalSubnet("192.168.1.0/24")
	mapper.MapIP("192.168.1.50", "workstation-1")

	var flushCount atomic.Int32
	var successfulFlushes atomic.Int32

	flushFn := func(ctx context.Context, obs []core.Observation) error {
		count := flushCount.Add(1)
		if count == 1 {
			// First flush fails with storage exhaustion
			return errors.New("database or disk is full: sqlite_full")
		}
		successfulFlushes.Add(1)
		return nil
	}

	collector, err := NewStreamingPacketCollector(
		WithStreamingReader(pr),
		WithStreamingDeviceMapper(mapper),
		WithStreamingInterval(15*time.Millisecond),
		WithStreamingFlush(flushFn),
	)
	if err != nil {
		t.Fatalf("failed to create collector: %v", err)
	}
	defer collector.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := collector.Start(ctx); err != nil {
		t.Fatalf("failed to start collector: %v", err)
	}

	// Write PCAP header
	hdr := buildSyntheticPCAP(binary.LittleEndian, false, linkTypeEthernet, nil, nil)
	if _, err := pw.Write(hdr); err != nil {
		t.Fatalf("failed to write header: %v", err)
	}

	// Write a packet
	pkt := makeEthernetIPv4TCP(net.ParseIP("192.168.1.50"), net.ParseIP("93.184.216.34"), 50000, 443, 64)
	var pktBuf bytes.Buffer
	t0 := time.Now()
	_ = binary.Write(&pktBuf, binary.LittleEndian, uint32(t0.Unix()))
	_ = binary.Write(&pktBuf, binary.LittleEndian, uint32(t0.Nanosecond()/1000))
	_ = binary.Write(&pktBuf, binary.LittleEndian, uint32(len(pkt)))
	_ = binary.Write(&pktBuf, binary.LittleEndian, uint32(len(pkt)))
	pktBuf.Write(pkt)

	if _, err := pw.Write(pktBuf.Bytes()); err != nil {
		t.Fatalf("failed to write packet: %v", err)
	}

	// Wait across multiple flush intervals:
	// Flush 1 will fail with sqlite_full, observations buffered back into buffer.
	// Flush 2 will succeed, proving the capture stream survived and observations were preserved.
	time.Sleep(60 * time.Millisecond)

	if flushCount.Load() < 2 {
		t.Fatalf("expected at least 2 flush attempts, got %d", flushCount.Load())
	}
	if successfulFlushes.Load() == 0 {
		t.Fatalf("expected successful flush after storage recovered, got %d", successfulFlushes.Load())
	}
}
