package collect

import (
	"project-sentinel/internal/health"
	"time"
)

func (b *StreamingBuffer) diagnostics(interval time.Duration) health.CollectionDiagnostics {
	b.mu.Lock()
	defer b.mu.Unlock()
	r := health.CollectionDiagnostics{
		Available:          true,
		Ingested:           b.accepted,
		CapacityRejections: b.dropped,
		BufferRetries:      b.retries,
		DroppedRecords:     b.discarded,
		BufferEntries:      len(b.aggregates),
		BufferCapacity:     b.maxEntries,
		FlushInterval:      interval.String(),
		Note:               "Process-lifetime attributed records. Capacity rejections may be recovered by flush/retry. Capture-driver/socket drops are not measured; these counters do not prove complete capture.",
	}
	if b.maxEntries > 0 {
		r.BufferUtilization = 100 * float64(len(b.aggregates)) / float64(b.maxEntries)
	}
	return r
}

func (b *StreamingBuffer) discard() {
	b.mu.Lock()
	b.discarded++
	b.mu.Unlock()
}

// Discard clears currently buffered observations.
func (b *StreamingBuffer) Discard() {
	b.discard()
}

func (b *StreamingBuffer) recordRetry() {
	b.mu.Lock()
	b.retries++
	b.mu.Unlock()
}

// RecordRetry increments the stream's persistence retry counter.
func (b *StreamingBuffer) RecordRetry() {
	b.recordRetry()
}

// CollectionDiagnostics reports measured capture and buffering counters.
func (s *StreamingPacketCollector) CollectionDiagnostics() health.CollectionDiagnostics {
	s.mu.Lock()
	running := s.running && s.err == nil
	if s.done != nil {
		select {
		case <-s.done:
			running = false
		default:
		}
	}
	s.mu.Unlock()
	b := s.collector.activeBuffer.Load()
	r := health.CollectionDiagnostics{Available: true, Unit: "attributed_packets", FlushInterval: s.interval.String()}
	if b != nil {
		r = b.diagnostics(s.interval)
	}
	r.Running = running
	r.Unit = "attributed_packets"
	r.FlushFailures = s.collector.flushFailures.Load()
	r.MalformedPackets = s.MalformedPackets()
	return r
}

// CollectionDiagnostics reports measured capture and buffering counters.
func (l *NetFlowListener) CollectionDiagnostics() health.CollectionDiagnostics {
	l.mu.Lock()
	defer l.mu.Unlock()
	r := health.CollectionDiagnostics{Available: true, FlushInterval: l.interval.String()}
	if l.buffer != nil {
		r = l.buffer.diagnostics(l.interval)
	}
	r.Running = l.running
	if l.done != nil {
		select {
		case <-l.done:
			r.Running = false
		default:
		}
	}
	r.FlushFailures = l.flushFailures.Load()
	r.Unit = "flow_records"
	if l.loss != nil && l.loss.enabled {
		r.SocketDropsAvailable = true
		r.SocketDrops = l.loss.dropped.Load()
		r.SocketDropSource = "Linux SO_RXQ_OVFL (receiver socket, latest received datagram)"
		r.Note = "Socket overflow is measured separately from application buffer losses. Exporter, network and capture-driver losses remain unmeasured; no complete-coverage claim."
	}
	return r
}

// CollectionDiagnostics exposes measured buffer counters to collector adapters.
func (b *StreamingBuffer) CollectionDiagnostics(interval time.Duration) health.CollectionDiagnostics {
	return b.diagnostics(interval)
}
