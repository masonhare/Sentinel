package collect

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"project-sentinel/internal/core"
)

// NetFlowOption configures a NetFlowListener.
type NetFlowOption func(*NetFlowListener)

// WithNetFlowExporter restricts reception to an explicitly selected exporter.
func WithNetFlowExporter(ip string) NetFlowOption {
	return func(l *NetFlowListener) { l.exporter = ip }
}

// WithNetFlowNotifications makes Collect drain already-persisted activity only.
func WithNetFlowNotifications() NetFlowOption {
	return func(l *NetFlowListener) { l.notifications = true }
}

// NetFlowStatus contains exporter, receive and parse counters.
type NetFlowStatus struct {
	Listening         bool      `json:"listening"`
	Exporter          string    `json:"exporter"`
	ValidDatagrams    uint64    `json:"validDatagrams"`
	Records           uint64    `json:"records"`
	RejectedDatagrams uint64    `json:"rejectedDatagrams"`
	DroppedRecords    uint64    `json:"droppedRecords"`
	LastReceived      time.Time `json:"lastReceived"`
	LastPersisted     time.Time `json:"lastPersisted"`
	PersistenceError  bool      `json:"persistenceError"`
	Sampling          uint16    `json:"samplingInterval"`
}

// WithNetFlowInterval sets the buffer flush interval for the NetFlow listener.
func WithNetFlowInterval(d time.Duration) NetFlowOption {
	return func(l *NetFlowListener) {
		if d > 0 {
			l.interval = d
		}
	}
}

// WithNetFlowFlush sets the callback invoked when a measurement interval flushes.
func WithNetFlowFlush(fn func(context.Context, []core.Observation) error) NetFlowOption {
	return func(l *NetFlowListener) {
		l.flush = fn
	}
}

// WithNetFlowDeviceMapper sets the device attribution mapper for the NetFlow listener.
func WithNetFlowDeviceMapper(m *DeviceMapper) NetFlowOption {
	return func(l *NetFlowListener) {
		if m != nil {
			l.mapper = m
		}
	}
}

// WithNetFlowMaxEntries sets the maximum unique conversation keys buffered per interval.
func WithNetFlowMaxEntries(n int) NetFlowOption {
	return func(l *NetFlowListener) {
		if n > 0 {
			l.maxEntries = n
		}
	}
}

// WithNetFlowPacketConn sets an existing PacketConn (e.g. for testing).
func WithNetFlowPacketConn(conn net.PacketConn) NetFlowOption {
	return func(l *NetFlowListener) {
		l.conn = conn
		l.ownsConn = false
	}
}

// NetFlowListener listens on a UDP port for live NetFlow v5 datagrams, aggregates
// flow records into bounded measurement intervals, and periodically flushes them.
type NetFlowListener struct {
	loss          *socketLossReader
	flushFailures atomic.Uint64
	addr          string
	conn          net.PacketConn
	ownsConn      bool
	mapper        *DeviceMapper
	interval      time.Duration
	maxEntries    int
	flush         func(context.Context, []core.Observation) error
	buffer        *StreamingBuffer
	exporter      string
	notifications bool
	pending       []core.Observation
	status        NetFlowStatus

	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
	done    chan struct{}
}

// Status returns the current receiver state and measured progress.
func (l *NetFlowListener) Status() NetFlowStatus {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.status
	s.Listening = l.running
	s.Exporter = l.exporter
	if l.buffer != nil {
		s.DroppedRecords = l.buffer.Dropped()
	}
	return s
}

// Dropped returns the cumulative number of dropped observations due to buffer capacity pressure.
func (l *NetFlowListener) Dropped() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buffer != nil {
		return l.buffer.Dropped()
	}
	return 0
}

// BufferRetries returns transient backpressure events that were recovered after a flush.
func (l *NetFlowListener) BufferRetries() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buffer != nil {
		return l.buffer.BufferRetries()
	}
	return 0
}

// DroppedRecords returns permanent observation losses due to the capacity ceiling.
func (l *NetFlowListener) DroppedRecords() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buffer != nil {
		return l.buffer.DroppedRecords()
	}
	return 0
}

// CapacityRejections returns the raw count of buffer capacity limit rejections.
func (l *NetFlowListener) CapacityRejections() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buffer != nil {
		return l.buffer.CapacityRejections()
	}
	return 0
}

func (l *NetFlowListener) persisted(ctx context.Context, batch []core.Observation) error {
	if len(batch) == 0 {
		return nil
	}
	var err error
	if l.flush != nil {
		err = l.flush(ctx, batch)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err != nil {
		l.status.PersistenceError = true
	}
	if err == nil {
		l.status.LastPersisted = time.Now().UTC()
		if l.notifications {
			// Retain activity keys; analysis loads full persisted window totals.
			seen := map[string]bool{}
			for _, o := range l.pending {
				seen[o.DeviceID+o.ObservedAt.Truncate(time.Second).String()] = true
			}
			for _, o := range batch {
				key := o.DeviceID + o.ObservedAt.Truncate(time.Second).String()
				if !seen[key] && len(l.pending) < 10000 {
					l.pending = append(l.pending, o)
					seen[key] = true
				}
			}
		}
	}
	return err
}

// NewNetFlowListener constructs a new NetFlow v5 UDP listener.
func NewNetFlowListener(listenAddr string, opts ...NetFlowOption) (*NetFlowListener, error) {
	if listenAddr == "" {
		return nil, errors.New("netflow listener requires a listen address")
	}

	l := &NetFlowListener{
		addr:       listenAddr,
		mapper:     NewDeviceMapper(),
		interval:   10 * time.Second,
		maxEntries: 10000,
		ownsConn:   true,
	}

	for _, opt := range opts {
		opt(l)
	}

	l.buffer = NewStreamingBuffer(l.maxEntries)
	if l.notifications {
		l.buffer.bucketWidth = time.Second
	}
	return l, nil
}

// Addr returns the local network address of the listener, or nil if not bound.
func (l *NetFlowListener) Addr() net.Addr {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.conn != nil {
		return l.conn.LocalAddr()
	}
	return nil
}

// Start begins listening for UDP datagrams and periodic measurement interval flushing.
func (l *NetFlowListener) Start(ctx context.Context) error {
	l.mu.Lock()
	if l.running {
		l.mu.Unlock()
		return nil
	}

	if l.conn == nil {
		conn, err := net.ListenPacket("udp", l.addr)
		if err != nil {
			l.mu.Unlock()
			return fmt.Errorf("listen netflow udp on %q: %w", l.addr, err)
		}
		l.conn = conn
		l.ownsConn = true
	}

	listenCtx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	l.running = true
	l.done = make(chan struct{})
	conn := l.conn
	l.loss = newSocketLossReader(conn)
	loss := l.loss
	l.mu.Unlock()

	var flushMu sync.Mutex
	doFlush := func(flushCtx context.Context) error {
		flushMu.Lock()
		defer flushMu.Unlock()
		batch := l.buffer.Drain()
		if len(batch) == 0 {
			return nil
		}
		err := l.persisted(flushCtx, batch)
		if err != nil {
			l.flushFailures.Add(1)
		}
		return err
	}

	stopFlusher := make(chan struct{})
	flusherDone := make(chan struct{})
	go func() {
		defer close(flusherDone)
		ticker := time.NewTicker(l.interval)
		defer ticker.Stop()
		for {
			select {
			case <-listenCtx.Done():
				return
			case <-stopFlusher:
				return
			case <-ticker.C:
				_ = doFlush(listenCtx)
			}
		}
	}()

	go func() {
		defer close(l.done)
		defer func() {
			close(stopFlusher)
			<-flusherDone
			drainCtx, drainCancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer drainCancel()
			_ = doFlush(drainCtx)
		}()

		buf := make([]byte, 65535)
		for {
			select {
			case <-listenCtx.Done():
				return
			default:
			}

			_ = conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
			n, from, err := loss.read(buf)
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				var netErr net.Error
				if errors.As(err, &netErr) && netErr.Timeout() {
					continue
				}
				select {
				case <-listenCtx.Done():
					return
				default:
					continue
				}
			}

			if l.exporter != "" {
				source, _, err := net.SplitHostPort(from.String())
				if err != nil || !net.ParseIP(source).Equal(net.ParseIP(l.exporter)) {
					l.mu.Lock()
					l.status.RejectedDatagrams++
					l.mu.Unlock()
					continue
				}
			}
			if !validNetFlow5(buf[:n]) {
				l.mu.Lock()
				l.status.RejectedDatagrams++
				l.mu.Unlock()
				continue
			}
			l.mu.Lock()
			l.status.ValidDatagrams++
			l.status.Records += uint64(binary.BigEndian.Uint16(buf[2:4]))
			l.status.LastReceived = time.Now().UTC()
			l.status.Sampling = binary.BigEndian.Uint16(buf[22:24]) & 0x3fff
			l.mu.Unlock()

			l.processDatagram(listenCtx, buf[:n], doFlush)
		}
	}()

	return nil
}

func validNetFlow5(data []byte) bool {
	if len(data) < 24 || binary.BigEndian.Uint16(data[:2]) != 5 {
		return false
	}
	count := int(binary.BigEndian.Uint16(data[2:4]))
	return count > 0 && count <= 30 && len(data) == 24+48*count && binary.BigEndian.Uint32(data[12:16]) < 1e9
}

// StartStreaming implements the StreamStarter interface.
func (l *NetFlowListener) StartStreaming(ctx context.Context) error {
	return l.Start(ctx)
}

func (l *NetFlowListener) processDatagram(ctx context.Context, data []byte, doFlush func(context.Context) error) {
	if len(data) < 24 {
		return
	}

	version := binary.BigEndian.Uint16(data[0:2])
	if version != 5 {
		return
	}

	count := binary.BigEndian.Uint16(data[2:4])
	if count == 0 || int(count)*48+24 > len(data) {
		return
	}

	unixSecs := binary.BigEndian.Uint32(data[8:12])
	unixNsecs := binary.BigEndian.Uint32(data[12:16])

	var flowTime time.Time
	if unixSecs > 0 {
		flowTime = time.Unix(int64(unixSecs), int64(unixNsecs)).UTC()
	} else {
		flowTime = time.Now().UTC()
	}

	for i := 0; i < int(count); i++ {
		offset := 24 + i*48
		rec := data[offset : offset+48]

		srcIP := net.IP(rec[0:4]).String()
		dstIP := net.IP(rec[4:8]).String()
		pkts := binary.BigEndian.Uint32(rec[16:20])
		octets := binary.BigEndian.Uint32(rec[20:24])
		dstPort := binary.BigEndian.Uint16(rec[34:36])
		protoNum := rec[38]

		protoName := resolveProtocol(protoNum, []byte{0, 0, byte(dstPort >> 8), byte(dstPort)})
		deviceID, destination := attributeIPEndpoints(l.mapper, srcIP, dstIP)
		if deviceID == "" || destination == "" {
			continue
		}

		conns := int(pkts)
		if conns <= 0 {
			conns = 1
		}

		obs := core.Observation{
			DeviceID:    deviceID,
			Destination: destination,
			Protocol:    protoName,
			Bytes:       int64(octets),
			Connections: conns,
			ObservedAt:  flowTime,
		}

		if !l.buffer.Add(obs) {
			_ = doFlush(ctx)
			if !l.buffer.Add(obs) {
				l.buffer.discard()
			} else {
				l.buffer.recordRetry()
			}
		}
	}
}

// Collect returns and drains any active observations in the buffer, implementing collect.Collector.
func (l *NetFlowListener) Collect(ctx context.Context) ([]core.Observation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if l.notifications {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.status.PersistenceError {
			return nil, errors.New("router flow persistence failed; inspect storage")
		}
		items := l.pending
		l.pending = nil
		if len(items) == 0 {
			return nil, ErrNoObservations
		}
		return items, nil
	}
	obs := l.buffer.Drain()
	if len(obs) == 0 {
		return nil, ErrNoObservations
	}
	if err := ValidateObservations(obs); err != nil {
		return nil, err
	}
	return obs, nil
}

// Flush drains the active buffer and invokes the flush callback.
func (l *NetFlowListener) Flush(ctx context.Context) error {
	obs := l.buffer.Drain()
	if len(obs) == 0 {
		return nil
	}
	return l.persisted(ctx, obs)
}

// Close gracefully stops the listener, closes UDP sockets promptly,
// and drains active buffers.
func (l *NetFlowListener) Close() error {
	l.mu.Lock()
	if !l.running && l.conn == nil {
		l.mu.Unlock()
		return nil
	}

	cancel := l.cancel
	conn := l.conn
	ownsConn := l.ownsConn
	done := l.done
	l.running = false
	l.conn = nil
	l.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	var closeErr error
	if conn != nil && ownsConn {
		closeErr = conn.Close()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
	return closeErr
}
