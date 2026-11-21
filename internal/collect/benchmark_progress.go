package collect

import (
	"context"
	"time"
)

// StreamBenchmarkProgress reports measured processed records and current Go heap usage.
type StreamBenchmarkProgress struct {
	Mode      StreamBenchmarkMode
	Processed uint64
	Elapsed   time.Duration
	HeapBytes uint64
}
type benchmarkProgressKey struct{}

// WithBenchmarkProgress enables optional interactive diagnostics without changing JSON reports.
// Callbacks add display overhead; omit them for comparable performance measurements.
func WithBenchmarkProgress(ctx context.Context, fn func(StreamBenchmarkProgress)) context.Context {
	return context.WithValue(ctx, benchmarkProgressKey{}, fn)
}
func benchmarkObserver(ctx context.Context) func(StreamBenchmarkProgress) {
	fn, _ := ctx.Value(benchmarkProgressKey{}).(func(StreamBenchmarkProgress))
	return fn
}
func benchmarkProgress(ctx context.Context, mode StreamBenchmarkMode, processed uint64, start time.Time, heap uint64) {
	if fn := benchmarkObserver(ctx); fn != nil {
		fn(StreamBenchmarkProgress{Mode: mode, Processed: processed, Elapsed: time.Since(start), HeapBytes: heap})
	}
}
