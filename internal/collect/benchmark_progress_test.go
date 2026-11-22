package collect

import (
	"context"
	"testing"
	"time"
)

func TestBufferBenchmarkProgressUsesMeasuredCounts(t *testing.T) {
	var samples []StreamBenchmarkProgress
	ctx := WithBenchmarkProgress(context.Background(), func(p StreamBenchmarkProgress) { samples = append(samples, p) })
	result, err := RunBufferBenchmark(ctx, 0, 10*time.Millisecond, 100, 1000, 10, time.Second, 0)
	if err != nil || result.TotalPackets != 100 || len(samples) == 0 {
		t.Fatal(result.TotalPackets, len(samples), err)
	}
	for _, s := range samples {
		if s.Mode != BenchmarkModeBuffer || s.Processed > 100 || s.Elapsed < 0 || s.HeapBytes == 0 {
			t.Fatal(s)
		}
	}
}
