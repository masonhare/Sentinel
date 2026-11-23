package collect

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"project-sentinel/internal/cleanup"
	"runtime"
	"runtime/debug"
	"sort"
	"sync"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
)

// StreamStarter is implemented by collectors that run a continuous streaming
// ingestion pipeline in the background.
type StreamStarter interface {
	StartStreaming(ctx context.Context) error
}

// growingReader waits at temporary EOF, including in the middle of a PCAP
// header or payload. It follows one append-only file; rotation is not supported.
type growingReader struct {
	io.Reader
	ctx context.Context
}

func (r *growingReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if err := r.ctx.Err(); err != nil {
			return 0, err
		}
		n, err := r.Reader.Read(p)
		if n > 0 && errors.Is(err, io.EOF) {
			return n, nil
		}
		if !errors.Is(err, io.EOF) {
			return n, err
		}
		timer := time.NewTimer(25 * time.Millisecond)
		select {
		case <-r.ctx.Done():
			timer.Stop()
			return 0, r.ctx.Err()
		case <-timer.C:
		}
	}
}

func (r *growingReader) Close() error {
	if closer, ok := r.Reader.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

// StreamingFlushFunc is called when a measurement interval flushes aggregated observations.
type StreamingFlushFunc func(ctx context.Context, observations []core.Observation) error

type streamingKey struct {
	bucket      time.Time
	deviceID    string
	destination string
	protocol    string
}

type streamingVal struct {
	bytes       int64
	connections int
	observedAt  time.Time
}

// StreamingBuffer aggregates raw network events within a measurement interval,
// strictly capping memory to maxEntries unique conversation keys.
type StreamingBuffer struct {
	bucketWidth time.Duration
	mu          sync.Mutex
	aggregates  map[streamingKey]*streamingVal
	maxEntries  int
	dropped     uint64
	accepted    uint64
	discarded   uint64
	retries     uint64
	idleCycles  uint64
}

// NewStreamingBuffer allocates a streaming aggregation buffer bounded by maxEntries.
func NewStreamingBuffer(maxEntries int) *StreamingBuffer {
	if maxEntries <= 0 {
		maxEntries = 10000
	}
	return &StreamingBuffer{
		aggregates: make(map[streamingKey]*streamingVal),
		maxEntries: maxEntries,
	}
}

// NewWindowedStreamingBuffer preserves separate measurement buckets while
// using the same bounded aggregation and loss accounting as packet ingestion.
func NewWindowedStreamingBuffer(maxEntries int, bucketWidth time.Duration) *StreamingBuffer {
	b := NewStreamingBuffer(maxEntries)
	b.bucketWidth = bucketWidth
	return b
}

// Add incorporates an observation into the active measurement interval.
// Returns false if the buffer has reached capacity and requires an immediate flush.
func (b *StreamingBuffer) Add(obs core.Observation) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	key := streamingKey{
		deviceID:    obs.DeviceID,
		destination: obs.Destination,
		protocol:    obs.Protocol,
	}
	if b.bucketWidth > 0 {
		key.bucket = obs.ObservedAt.UTC().Truncate(b.bucketWidth)
	}

	entry, ok := b.aggregates[key]
	if !ok {
		if len(b.aggregates) >= b.maxEntries {
			b.dropped++
			return false
		}
		b.aggregates[key] = &streamingVal{
			bytes:       obs.Bytes,
			connections: obs.Connections,
			observedAt:  obs.ObservedAt,
		}
		b.accepted++
		return true
	}

	entry.bytes += obs.Bytes
	entry.connections += obs.Connections
	if obs.ObservedAt.After(entry.observedAt) {
		entry.observedAt = obs.ObservedAt
	}
	b.accepted++
	return true
}

// Dropped returns the number of observation events rejected because maxEntries was exceeded.
func (b *StreamingBuffer) Dropped() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.dropped
}

// Accepted returns the number of observation events successfully incorporated into the buffer.
func (b *StreamingBuffer) Accepted() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.accepted
}

// BufferRetries returns transient backpressure events that were recovered after a flush.
func (b *StreamingBuffer) BufferRetries() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.retries
}

// DroppedRecords returns permanent observation losses due to the capacity ceiling.
func (b *StreamingBuffer) DroppedRecords() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.discarded
}

// CapacityRejections returns the raw count of buffer capacity limit rejections.
func (b *StreamingBuffer) CapacityRejections() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.dropped
}

// Cap returns the maximum capacity of the buffer.
func (b *StreamingBuffer) Cap() int {
	return b.maxEntries
}

// ResetDropped clears the dropped counter.
func (b *StreamingBuffer) ResetDropped() {
	b.mu.Lock()
	b.dropped = 0
	b.mu.Unlock()
}

// Compact opportunistically compacts the buffer and releases unused heap capacity
// to the operating system during traffic lulls.
func (b *StreamingBuffer) Compact() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.compactLocked()
}

func (b *StreamingBuffer) compactLocked() {
	if len(b.aggregates) == 0 {
		b.aggregates = make(map[streamingKey]*streamingVal)
	}
	runtime.GC()
	debug.FreeOSMemory()
}

// Drain extracts all aggregated observations in the buffer, sorts them deterministically,
// resets the internal map to bound memory, and compacts memory during traffic lulls.
func (b *StreamingBuffer) Drain() []core.Observation {
	b.mu.Lock()
	defer b.mu.Unlock()

	if len(b.aggregates) == 0 {
		b.idleCycles++
		// Opportunistic compaction during consecutive idle flush cycles
		if b.idleCycles == 2 || (b.idleCycles > 2 && b.idleCycles%10 == 0) {
			b.compactLocked()
		}
		return nil
	}
	b.idleCycles = 0

	results := make([]core.Observation, 0, len(b.aggregates))
	for k, v := range b.aggregates {
		results = append(results, core.Observation{
			DeviceID:    k.deviceID,
			Destination: k.destination,
			Protocol:    k.protocol,
			Bytes:       v.bytes,
			Connections: v.connections,
			ObservedAt:  v.observedAt,
		})
	}
	b.aggregates = make(map[streamingKey]*streamingVal)

	sort.Slice(results, func(i, j int) bool {
		if results[i].DeviceID != results[j].DeviceID {
			return results[i].DeviceID < results[j].DeviceID
		}
		if results[i].Destination != results[j].Destination {
			return results[i].Destination < results[j].Destination
		}
		if results[i].Protocol != results[j].Protocol {
			return results[i].Protocol < results[j].Protocol
		}
		return results[i].ObservedAt.Before(results[j].ObservedAt)
	})

	return results[:len(results):len(results)]
}

// Len returns the number of active conversation aggregations currently in the buffer.
func (b *StreamingBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.aggregates)
}

// Stream reads continuously from a packet stream (such as a named pipe, FIFO, or socket),
// aggregating observations into measurement intervals, and periodically flushing them.
func (c *PacketCollector) Stream(ctx context.Context, r io.Reader, interval time.Duration, flush func(context.Context, []core.Observation) error) error {
	return c.streamInternal(ctx, r, interval, false, 10000, flush)
}

// StreamWithTail reads continuously from a growing capture file, waiting on EOF for new packets
// until context cancellation.
func (c *PacketCollector) StreamWithTail(ctx context.Context, r io.Reader, interval time.Duration, flush func(context.Context, []core.Observation) error) error {
	return c.streamInternal(ctx, r, interval, true, 10000, flush)
}

// StreamFromProvider reads continuously using the collector's configured PacketReaderProvider.
func (c *PacketCollector) StreamFromProvider(ctx context.Context, interval time.Duration, flush func(context.Context, []core.Observation) error) error {
	if c.provider == nil {
		return errors.New("packet reader provider is required")
	}
	reader, err := c.provider(ctx)
	if err != nil {
		return fmt.Errorf("open packet stream: %w", err)
	}
	if reader == nil {
		return ErrNoObservations
	}
	if closer, ok := reader.(io.Closer); ok {
		defer cleanup.Close(closer)
	}
	return c.Stream(ctx, reader, interval, flush)
}

func (c *PacketCollector) streamInternal(ctx context.Context, r io.Reader, interval time.Duration, tail bool, maxEntries int, flush func(context.Context, []core.Observation) error) (retErr error) {
	ctx, cancel := context.WithCancel(ctx)
	flushErrors := make(chan error, 1)
	defer func() {
		cancel()
		select {
		case err := <-flushErrors:
			retErr = fmt.Errorf("persist streaming observations: %w", err)
		default:
		}
	}()
	if tail {
		// Retain io.ReadFull's partial header/payload state while the writer
		// appends. Retrying whole packets after EOF would discard partial bytes.
		r = &growingReader{Reader: r, ctx: ctx}
	}
	if interval <= 0 {
		interval = 10 * time.Second
	}
	if maxEntries <= 0 {
		maxEntries = 10000
	}

	header, err := readPCAPHeader(r)
	if err != nil {
		return err
	}

	buffer := NewStreamingBuffer(maxEntries)
	c.activeBuffer.Store(buffer)
	var seenReset int64
	if c.timeBuckets {
		buffer.bucketWidth = time.Second
	}
	var flushMu sync.Mutex

	doFlush := func(flushCtx context.Context) error {
		flushMu.Lock()
		defer flushMu.Unlock()
		batch := buffer.Drain()
		if len(batch) == 0 {
			return nil
		}
		if flush != nil {
			if err := flush(flushCtx, batch); err != nil {
				c.flushFailures.Add(1)
				// Storage edge case: if disk is exhausted or database is read-only,
				// gracefully buffer pending observations back up to maxEntries.
				if store.IsStorageExhausted(err) {
					for _, obs := range batch {
						buffer.Add(obs)
					}
					return err
				}
				select {
				case flushErrors <- err:
				default:
				}
				cancel()
				return err
			}
		}
		return nil
	}

	stopFlusher := make(chan struct{})
	flusherDone := make(chan struct{})
	go func() {
		defer close(flusherDone)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stopFlusher:
				return
			case <-ticker.C:
				_ = doFlush(ctx)
			}
		}
	}()

	// Ensure closer is invoked if context is canceled
	if closer, ok := r.(io.Closer); ok {
		go func() {
			<-ctx.Done()
			_ = closer.Close()
		}()
	}

	defer func() {
		close(stopFlusher)
		<-flusherDone
		// Drain and flush any remaining active buffer on shutdown
		drainCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = doFlush(drainCtx)
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		pktTime, origLen, pktData, err := readPCAPPacket(r, header)
		if err != nil {
			if errors.Is(err, io.EOF) {
				if tail {
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(25 * time.Millisecond):
						continue
					}
				}
				return nil
			}
			if errors.Is(err, net.ErrClosed) || errors.Is(err, io.ErrClosedPipe) || errors.Is(err, os.ErrClosed) {
				return nil
			}
			return fmt.Errorf("read streaming packet: %w", err)
		}

		srcIP, dstIP, srcMAC, dstMAC, protocol, bytesTransferred := c.parsePacketPayload(header.linkType, pktData, origLen)
		cutoff := c.resetAfter.Load()
		if cutoff != seenReset {
			c.dnsQuestions = nil
			seenReset = cutoff
		}
		if cutoff != 0 && pktTime.Before(time.Unix(0, cutoff)) {
			continue
		}
		if c.observer != nil {
			c.observer(c.packetContext(header.linkType, pktData, srcIP, dstIP, srcMAC, dstMAC, pktTime))
		}
		if srcIP == "" || dstIP == "" {
			continue
		}

		deviceID, destination := c.attributeEndpoints(srcIP, dstIP, srcMAC, dstMAC)
		if c.timeBuckets && (deviceID == "0.0.0.0" || deviceID == "::") {
			continue
		}
		if deviceID == "" || destination == "" {
			continue
		}

		obs := core.Observation{
			DeviceID:    deviceID,
			Destination: destination,
			Protocol:    protocol,
			Bytes:       bytesTransferred,
			Connections: 1,
			ObservedAt:  pktTime,
		}

		if !buffer.Add(obs) {
			// Memory capacity reached: flush immediately without unbounded growth
			_ = doFlush(ctx)
			if !buffer.Add(obs) {
				buffer.discard()
			} else {
				buffer.recordRetry()
			}
		}
	}
}

// StreamingPacketOption configures a StreamingPacketCollector.
type StreamingPacketOption func(*StreamingPacketCollector)

// WithStreamingReader sets the input reader for the streaming packet collector.
func WithStreamingReader(r io.Reader) StreamingPacketOption {
	return func(s *StreamingPacketCollector) {
		s.reader = r
	}
}

// WithStreamingReaderOpener configures a dynamic reader provider for stream rebinding / reconnects.
func WithStreamingReaderOpener(opener func(ctx context.Context) (io.Reader, error)) StreamingPacketOption {
	return func(s *StreamingPacketCollector) {
		s.readerOpener = opener
	}
}

// WithStreamingRebind is an alias for WithStreamingReaderOpener.
func WithStreamingRebind(opener func(ctx context.Context) (io.Reader, error)) StreamingPacketOption {
	return WithStreamingReaderOpener(opener)
}

// EnableLiveMetadata preserves fixed time boundaries and emits passive context.
// Configure before Start; the callback must not retain packet byte buffers.
func (s *StreamingPacketCollector) EnableLiveMetadata(observer func(PacketContext)) {
	s.collector.observer = observer
	s.collector.timeBuckets = true
	s.buffer.bucketWidth = time.Second
}

// ResetAfter preserves the reader offset and rejects older packets without
// replaying the growing capture. Live buffers are separated into one-second keys.
func (s *StreamingPacketCollector) ResetAfter(at time.Time) {
	if at.IsZero() {
		return
	}
	s.collector.resetAfter.Store(at.UnixNano())
	s.buffer.Drain()
}

// WithStreamingPacketFile sets a file path (or named pipe / FIFO) as the stream source.
func WithStreamingPacketFile(path string) StreamingPacketOption {
	return func(s *StreamingPacketCollector) {
		s.filePath = path
	}
}

// WithStreamingInterval sets the measurement buffer flush interval.
func WithStreamingInterval(d time.Duration) StreamingPacketOption {
	return func(s *StreamingPacketCollector) {
		if d > 0 {
			s.interval = d
		}
	}
}

// WithStreamingFlush sets the callback invoked on each measurement interval flush.
func WithStreamingFlush(fn func(context.Context, []core.Observation) error) StreamingPacketOption {
	return func(s *StreamingPacketCollector) {
		s.flush = fn
	}
}

// WithStreamingDeviceMapper sets the device attribution mapper.
func WithStreamingDeviceMapper(m *DeviceMapper) StreamingPacketOption {
	return func(s *StreamingPacketCollector) {
		if m != nil {
			s.mapper = m
		}
	}
}

// WithStreamingTail enables tailing mode for a growing capture file.
func WithStreamingTail(enabled bool) StreamingPacketOption {
	return func(s *StreamingPacketCollector) {
		s.tailGrowing = enabled
	}
}

// WithStreamingMaxEntries sets the maximum unique conversation keys buffered per interval.
func WithStreamingMaxEntries(n int) StreamingPacketOption {
	return func(s *StreamingPacketCollector) {
		if n > 0 {
			s.maxEntries = n
		}
	}
}

// StreamingPacketCollector manages continuous streaming packet capture from pipes,
// sockets, or growing files, buffering observations and flushing periodically.
type StreamingPacketCollector struct {
	reader       io.Reader
	filePath     string
	readerOpener func(ctx context.Context) (io.Reader, error)
	parentCtx    context.Context
	mapper       *DeviceMapper
	interval     time.Duration
	maxEntries   int
	tailGrowing  bool
	flush        func(context.Context, []core.Observation) error
	buffer       *StreamingBuffer
	collector    *PacketCollector

	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
	closer  io.Closer
	done    chan struct{}
	err     error
}

// NewStreamingPacketCollector constructs a new StreamingPacketCollector.
func NewStreamingPacketCollector(opts ...StreamingPacketOption) (*StreamingPacketCollector, error) {
	s := &StreamingPacketCollector{
		mapper:     NewDeviceMapper(),
		interval:   10 * time.Second,
		maxEntries: 10000,
	}
	for _, opt := range opts {
		opt(s)
	}

	s.buffer = NewStreamingBuffer(s.maxEntries)
	s.collector = NewPacketCollector(nil, WithDeviceMapper(s.mapper))
	return s, nil
}

// MalformedPackets returns the count of malformed packets detected and cleanly dropped.
func (s *StreamingPacketCollector) MalformedPackets() uint64 {
	if s == nil || s.collector == nil {
		return 0
	}
	return s.collector.MalformedPackets()
}

// Start begins continuous background reading and periodic flushing.
func (s *StreamingPacketCollector) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil
	}

	s.parentCtx = ctx
	streamCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.running = true
	s.err = nil
	s.done = make(chan struct{})

	var reader io.Reader
	if s.reader != nil {
		reader = s.reader
	} else if s.filePath != "" {
		f, err := os.Open(s.filePath)
		if err != nil {
			s.running = false
			s.mu.Unlock()
			cancel()
			return fmt.Errorf("open streaming capture file %q: %w", s.filePath, err)
		}
		reader = f
		s.closer = f
	} else if s.readerOpener != nil {
		r, err := s.readerOpener(ctx)
		if err != nil {
			s.running = false
			s.mu.Unlock()
			cancel()
			return fmt.Errorf("open packet stream reader: %w", err)
		}
		reader = r
		if c, ok := r.(io.Closer); ok {
			s.closer = c
		}
	} else {
		s.running = false
		s.mu.Unlock()
		cancel()
		return errors.New("streaming packet collector requires an input reader, file path, or reader opener")
	}

	if closer, ok := reader.(io.Closer); ok && s.closer == nil {
		s.closer = closer
	}
	s.reader = reader
	s.mu.Unlock()

	go func() {
		defer close(s.done)
		err := s.collector.streamInternal(streamCtx, reader, s.interval, s.tailGrowing, s.maxEntries, func(fCtx context.Context, obs []core.Observation) error {
			if s.flush != nil {
				if err := s.flush(fCtx, obs); err != nil {
					return err
				}
			}
			// Publish activity for scheduled analysis only after persistence.
			for _, o := range obs {
				s.buffer.Add(o)
			}
			return nil
		})
		s.mu.Lock()
		s.running = false
		if err != nil && !errors.Is(err, context.Canceled) {
			s.err = err
		}
		s.mu.Unlock()
	}()

	return nil
}

// Rebind re-establishes a dropped capture stream by invoking the configured reader opener.
func (s *StreamingPacketCollector) Rebind(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.readerOpener == nil {
		return errors.New("no reader opener configured for rebind")
	}

	if s.closer != nil {
		_ = s.closer.Close()
		s.closer = nil
	}

	newReader, err := s.readerOpener(ctx)
	if err != nil {
		s.err = err
		s.running = false
		return err
	}

	if c, ok := newReader.(io.Closer); ok {
		s.closer = c
	}
	s.reader = newReader

	if s.cancel != nil {
		s.cancel()
	}

	streamCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.running = true
	s.err = nil
	s.done = make(chan struct{})

	reader := newReader
	go func() {
		defer close(s.done)
		err := s.collector.streamInternal(streamCtx, reader, s.interval, s.tailGrowing, s.maxEntries, func(fCtx context.Context, obs []core.Observation) error {
			if s.flush != nil {
				if err := s.flush(fCtx, obs); err != nil {
					return err
				}
			}
			for _, o := range obs {
				s.buffer.Add(o)
			}
			return nil
		})
		s.mu.Lock()
		s.running = false
		if err != nil && !errors.Is(err, context.Canceled) {
			s.err = err
		}
		s.mu.Unlock()
	}()

	return nil
}

// StartStreaming implements the StreamStarter interface.
func (s *StreamingPacketCollector) StartStreaming(ctx context.Context) error {
	return s.Start(ctx)
}

// Collect returns and drains any active observations in the buffer, implementing collect.Collector.
func (s *StreamingPacketCollector) Collect(ctx context.Context) ([]core.Observation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	obs := s.buffer.Drain()
	if len(obs) == 0 {
		s.mu.Lock()
		err := s.err
		s.mu.Unlock()
		if err != nil {
			return nil, err
		}
		return nil, ErrNoObservations
	}
	if err := ValidateObservations(obs); err != nil {
		return nil, err
	}
	return obs, nil
}

// Flush drains the active buffer and invokes the flush callback.
func (s *StreamingPacketCollector) Flush(ctx context.Context) error {
	obs := s.buffer.Drain()
	if len(obs) == 0 {
		return nil
	}
	if s.flush != nil {
		return s.flush(ctx, obs)
	}
	return nil
}

// Compact opportunistically compacts collector buffers and releases unused heap capacity to OS.
func (s *StreamingPacketCollector) Compact() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.buffer != nil {
		s.buffer.Compact()
	}
	b := s.collector.activeBuffer.Load()
	if b != nil {
		b.Compact()
	}
}

// Dropped returns the total number of dropped observations due to buffer capacity pressure.
func (s *StreamingPacketCollector) Dropped() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.buffer != nil {
		return s.buffer.Dropped()
	}
	return 0
}

// BufferRetries returns transient backpressure events that were recovered after a flush.
func (s *StreamingPacketCollector) BufferRetries() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.buffer != nil {
		return s.buffer.BufferRetries()
	}
	return 0
}

// DroppedRecords returns permanent observation losses due to the capacity ceiling.
func (s *StreamingPacketCollector) DroppedRecords() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.buffer != nil {
		return s.buffer.DroppedRecords()
	}
	return 0
}

// CapacityRejections returns the raw count of buffer capacity limit rejections.
func (s *StreamingPacketCollector) CapacityRejections() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.buffer != nil {
		return s.buffer.CapacityRejections()
	}
	return 0
}

// Close gracefully stops the streaming collector, drains remaining buffers,
// and closes underlying streams.
func (s *StreamingPacketCollector) Close() error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return nil
	}
	cancel := s.cancel
	closer := s.closer
	done := s.done
	s.running = false
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if closer != nil {
		_ = closer.Close()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
	return nil
}
