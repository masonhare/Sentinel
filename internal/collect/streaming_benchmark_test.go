package collect

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func BenchmarkStreamingBuffer_Add(b *testing.B) {
	buf := NewStreamingBuffer(10000)
	obsList := GenerateSyntheticObservations(10000, 500, time.Now().UTC())

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		o := obsList[i%len(obsList)]
		if !buf.Add(o) {
			buf.Drain()
			buf.Add(o)
		}
	}
}

func BenchmarkStreamingBuffer_Drain(b *testing.B) {
	for _, size := range []int{100, 1000, 5000} {
		b.Run(fmt.Sprintf("Size-%d", size), func(b *testing.B) {
			obsList := GenerateSyntheticObservations(size, size, time.Now().UTC())
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				buf := NewStreamingBuffer(size)
				for _, o := range obsList {
					buf.Add(o)
				}
				b.StartTimer()
				drained := buf.Drain()
				if len(drained) != size {
					b.Fatalf("expected %d drained, got %d", size, len(drained))
				}
			}
		})
	}
}

func BenchmarkPCAPStreamingIngestion(b *testing.B) {
	pcapBytes := GenerateSyntheticPCAPStream(10000, 100, time.Now().UTC())
	mapper := NewDeviceMapper()
	mapper.AddLocalSubnet("192.168.1.0/24")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		collector := NewPacketCollectorFromReader(bytes.NewReader(pcapBytes), WithDeviceMapper(mapper))
		obs, err := collector.Collect(context.Background())
		if err != nil {
			b.Fatalf("Collect failed: %v", err)
		}
		if len(obs) == 0 {
			b.Fatal("expected observations")
		}
	}
}

func TestStreamingBuffer_BoundedMemoryUnderPressure(t *testing.T) {
	maxEntries := 200
	buf := NewStreamingBuffer(maxEntries)

	if buf.Cap() != maxEntries {
		t.Fatalf("expected capacity %d, got %d", maxEntries, buf.Cap())
	}

	totalUnique := 1000
	observations := GenerateSyntheticObservations(totalUnique, totalUnique, time.Now().UTC())

	var rejectedCount int
	for _, o := range observations {
		if !buf.Add(o) {
			rejectedCount++
		}
	}

	if buf.Len() > maxEntries {
		t.Fatalf("buffer exceeded maxEntries: got %d, max %d", buf.Len(), maxEntries)
	}

	if buf.Dropped() != uint64(rejectedCount) {
		t.Fatalf("expected %d drops, got %d", rejectedCount, buf.Dropped())
	}

	expectedRejections := totalUnique - maxEntries
	if rejectedCount != expectedRejections {
		t.Fatalf("expected %d rejected additions, got %d", expectedRejections, rejectedCount)
	}

	// Drain empties the buffer and allows new entries
	drained := buf.Drain()
	if len(drained) != maxEntries {
		t.Fatalf("expected %d drained entries, got %d", maxEntries, len(drained))
	}
	if buf.Len() != 0 {
		t.Fatalf("expected buffer length 0 after drain, got %d", buf.Len())
	}

	// Add succeeds again after drain
	ok := buf.Add(observations[0])
	if !ok {
		t.Fatal("expected Add to succeed after buffer drain")
	}
	if buf.Len() != 1 {
		t.Fatalf("expected buffer length 1, got %d", buf.Len())
	}

	buf.ResetDropped()
	if buf.Dropped() != 0 {
		t.Fatalf("expected dropped count 0 after reset, got %d", buf.Dropped())
	}
}

func TestStreamingBenchmark_SyntheticPCAPBurst(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	res, err := RunPCAPBenchmark(ctx, 5000, 200*time.Millisecond, 1000, 1000, 50, 100*time.Millisecond, 0)
	if err != nil {
		t.Fatalf("RunPCAPBenchmark failed: %v", err)
	}

	if res.TotalPackets != 1000 {
		t.Errorf("expected 1000 packets, got %d", res.TotalPackets)
	}
	if res.AchievedRatePps <= 0 {
		t.Errorf("expected positive achieved rate, got %.2f", res.AchievedRatePps)
	}
	if res.ThroughputMBps <= 0 {
		t.Errorf("expected positive throughput, got %.2f", res.ThroughputMBps)
	}
	if !res.OOMSafe {
		t.Error("expected OOMSafe to be true")
	}
	if res.AggregationRatio < 1.0 {
		t.Errorf("expected aggregation ratio >= 1.0, got %.2f", res.AggregationRatio)
	}
}

func TestStreamingBenchmark_SyntheticNetFlowBurst(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	res, err := RunNetFlowBenchmark(ctx, 5000, 200*time.Millisecond, 1000, 1000, 50, 100*time.Millisecond, 0)
	if err != nil {
		t.Fatalf("RunNetFlowBenchmark failed: %v", err)
	}

	if res.TotalPackets != 1000 {
		t.Errorf("expected 1000 flow records, got %d", res.TotalPackets)
	}
	if res.AchievedRatePps <= 0 {
		t.Errorf("expected positive achieved rate, got %.2f", res.AchievedRatePps)
	}
	if !res.OOMSafe {
		t.Error("expected OOMSafe to be true")
	}
}

func TestStreamingBenchmark_BufferAggregation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 5,000 packets with only 25 unique conversations should aggregate aggressively (approx 200:1)
	res, err := RunBufferBenchmark(ctx, 20000, 200*time.Millisecond, 5000, 1000, 25, 500*time.Millisecond, 0)
	if err != nil {
		t.Fatalf("RunBufferBenchmark failed: %v", err)
	}

	if res.TotalPackets != 5000 {
		t.Errorf("expected 5000 packets, got %d", res.TotalPackets)
	}
	if res.AggregationRatio < 10.0 {
		t.Errorf("expected aggregation ratio >= 10.0, got %.2f", res.AggregationRatio)
	}
	if res.Memory.PeakHeapInUseBytes == 0 {
		t.Error("expected non-zero peak heap measurement")
	}
}

func TestStreamingBenchmark_SuiteExecution(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cfg := QuickStreamBenchmarkConfig()
	cfg.Rates = []int{1000} // fast single rate smoke
	cfg.Duration = 100 * time.Millisecond
	cfg.BurstPackets = 200

	report, err := RunStreamBenchmark(ctx, cfg)
	if err != nil {
		t.Fatalf("RunStreamBenchmark failed: %v", err)
	}

	if len(report.Scenarios) != 3 {
		t.Fatalf("expected 3 scenarios (buffer, pcap, netflow), got %d", len(report.Scenarios))
	}

	// 1. Verify JSON serialization
	jsonData, err := report.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON failed: %v", err)
	}
	var unmarshaled StreamBenchmarkReport
	if err := json.Unmarshal(jsonData, &unmarshaled); err != nil {
		t.Fatalf("unmarshal JSON failed: %v", err)
	}
	if len(unmarshaled.Scenarios) != 3 {
		t.Errorf("expected 3 scenarios in unmarshaled JSON, got %d", len(unmarshaled.Scenarios))
	}

	// 2. Verify Markdown serialization
	md := report.ToMarkdown()
	if !strings.Contains(md, "# Project Sentinel: High-Throughput Streaming Ingestion Benchmark") {
		t.Errorf("markdown missing title header:\n%s", md)
	}
	if !strings.Contains(md, "| Scenario | Mode | Target (pps) |") {
		t.Errorf("markdown missing scaling table:\n%s", md)
	}
	if !strings.Contains(md, "## Operational Sizing Guidance") {
		t.Errorf("markdown missing operational sizing guidance:\n%s", md)
	}

	// 3. Verify human-readable summary text
	summaryText := report.FormatSummaryText()
	if !strings.Contains(summaryText, "PROJECT SENTINEL: HIGH-THROUGHPUT STREAMING BENCHMARK REPORT") {
		t.Errorf("summary text missing header:\n%s", summaryText)
	}
}

func TestStreamingBenchmark_SlowFlushLatencyAndDrops(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Slow flush of 20ms with 500 packets and maxEntries=50
	res, err := RunBufferBenchmark(ctx, 5000, 200*time.Millisecond, 500, 50, 200, 50*time.Millisecond, 20*time.Millisecond)
	if err != nil {
		t.Fatalf("RunBufferBenchmark failed: %v", err)
	}

	if res.FlushLatency.Mean < 10*time.Millisecond {
		t.Errorf("expected mean flush latency >= 10ms, got %v", res.FlushLatency.Mean)
	}
	if res.FlushCount == 0 {
		t.Error("expected at least 1 flush operation")
	}
}
