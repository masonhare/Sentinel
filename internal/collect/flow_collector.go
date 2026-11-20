package collect

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"project-sentinel/internal/cleanup"
	"project-sentinel/internal/timeutil"
	"sort"
	"strconv"
	"strings"
	"time"

	"project-sentinel/internal/core"
)

// FlowLogFormat represents supported flow log file encodings.
type FlowLogFormat string

// Supported file-based flow input formats.
const (
	// FormatAuto selects flow-log format detection.
	FormatAuto      FlowLogFormat = "auto"
	FormatNetFlowV5 FlowLogFormat = "netflow5"
	FormatJSON      FlowLogFormat = "json"
	FormatCSV       FlowLogFormat = "csv"
)

// FlowReaderProvider produces an io.Reader containing flow log data.
type FlowReaderProvider func(ctx context.Context) (io.Reader, error)

// FlowLogCollectorOption configures a FlowLogCollector.
type FlowLogCollectorOption func(*FlowLogCollector)

// FlowLogCollector ingests network flow metadata from router flow logs
// (NetFlow v5 binary datagrams, JSON lines, or CSV files).
type FlowLogCollector struct {
	provider FlowReaderProvider
	format   FlowLogFormat
	mapper   *DeviceMapper
}

// WithFlowFormat sets the flow log format (defaults to FormatAuto).
func WithFlowFormat(f FlowLogFormat) FlowLogCollectorOption {
	return func(c *FlowLogCollector) {
		c.format = f
	}
}

// WithFlowDeviceMapper sets a custom DeviceMapper for device identification.
func WithFlowDeviceMapper(m *DeviceMapper) FlowLogCollectorOption {
	return func(c *FlowLogCollector) {
		if m != nil {
			c.mapper = m
		}
	}
}

// NewFlowLogCollector creates a FlowLogCollector from a reader provider.
func NewFlowLogCollector(provider FlowReaderProvider, opts ...FlowLogCollectorOption) *FlowLogCollector {
	c := &FlowLogCollector{
		provider: provider,
		format:   FormatAuto,
		mapper:   NewDeviceMapper(),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// NewFlowLogCollectorFromReader creates a collector that reads from a static io.Reader.
func NewFlowLogCollectorFromReader(r io.Reader, opts ...FlowLogCollectorOption) *FlowLogCollector {
	return NewFlowLogCollector(func(ctx context.Context) (io.Reader, error) {
		return r, nil
	}, opts...)
}

// Collect reads flow metadata from the configured source, normalizes and aggregates records,
// and returns validated core observations.
func (c *FlowLogCollector) Collect(ctx context.Context) ([]core.Observation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.provider == nil {
		return nil, errors.New("flow reader provider is required")
	}

	reader, err := c.provider(ctx)
	if err != nil {
		return nil, fmt.Errorf("open flow stream: %w", err)
	}
	if reader == nil {
		return nil, ErrNoObservations
	}
	if closer, ok := reader.(io.Closer); ok {
		defer cleanup.Close(closer)
	}

	// Buffer initial bytes for format detection if set to Auto
	bufReader := bufio.NewReader(reader)
	format := c.format
	if format == FormatAuto || format == "" {
		format = detectFormat(bufReader)
	}

	var rawObservations []core.Observation
	switch format {
	case FormatNetFlowV5:
		rawObservations, err = c.parseNetFlowV5(ctx, bufReader)
	case FormatJSON:
		rawObservations, err = c.parseJSON(ctx, bufReader)
	case FormatCSV:
		rawObservations, err = c.parseCSV(ctx, bufReader)
	default:
		return nil, fmt.Errorf("unsupported flow log format %q", format)
	}

	if err != nil {
		return nil, err
	}

	if len(rawObservations) == 0 {
		return nil, ErrNoObservations
	}

	aggregated := c.aggregate(rawObservations)
	if len(aggregated) == 0 {
		return nil, ErrNoObservations
	}

	if err := ValidateObservations(aggregated); err != nil {
		return nil, err
	}

	return aggregated, nil
}

// ListenUDP starts a UDP listener on listenAddr for live NetFlow v5 datagrams,
// buffering observations into measurement intervals, and flushing periodically.
func (c *FlowLogCollector) ListenUDP(ctx context.Context, listenAddr string, interval time.Duration, flush func(context.Context, []core.Observation) error) error {
	listener, err := NewNetFlowListener(listenAddr,
		WithNetFlowDeviceMapper(c.mapper),
		WithNetFlowInterval(interval),
		WithNetFlowFlush(flush),
	)
	if err != nil {
		return err
	}
	defer cleanup.Close(listener)

	if err := listener.Start(ctx); err != nil {
		return err
	}

	<-ctx.Done()
	return ctx.Err()
}

func detectFormat(br *bufio.Reader) FlowLogFormat {
	peek, err := br.Peek(4)
	if err != nil || len(peek) < 2 {
		return FormatJSON
	}

	// NetFlow v5 starts with uint16 version = 5
	if binary.BigEndian.Uint16(peek[0:2]) == 5 {
		return FormatNetFlowV5
	}

	// Check for JSON ({ or [)
	trimmed := bytes.TrimSpace(peek)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		return FormatJSON
	}

	// Default fallback to CSV
	return FormatCSV
}

type jsonFlowRecord struct {
	DeviceID    string    `json:"deviceId"`
	Destination string    `json:"destination"`
	Protocol    string    `json:"protocol"`
	Bytes       int64     `json:"bytes"`
	Connections int       `json:"connections"`
	Timestamp   string    `json:"timestamp"`
	ObservedAt  time.Time `json:"observedAt"`

	// Also support alternate common flow export field names
	SrcIP   string `json:"src_ip"`
	DstIP   string `json:"dst_ip"`
	Proto   string `json:"proto"`
	Packets int    `json:"packets"`
	TimeStr string `json:"time"`
}

func (c *FlowLogCollector) parseJSON(ctx context.Context, r io.Reader) ([]core.Observation, error) {
	scanner := bufio.NewScanner(r)
	// Allow larger buffer for long JSON lines
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	var list []core.Observation

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}

		var rec jsonFlowRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			return nil, fmt.Errorf("parse json flow line: %w", err)
		}

		obs, err := c.convertJSONRecord(rec)
		if err != nil {
			return nil, err
		}
		list = append(list, obs)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read json flow lines: %w", err)
	}

	return list, nil
}

func (c *FlowLogCollector) convertJSONRecord(rec jsonFlowRecord) (core.Observation, error) {
	devID := strings.TrimSpace(rec.DeviceID)
	srcIP := strings.TrimSpace(rec.SrcIP)
	dst := strings.TrimSpace(rec.Destination)
	dstIP := strings.TrimSpace(rec.DstIP)

	if devID == "" && srcIP != "" {
		devID = c.mapper.ResolveDevice(srcIP, "")
	}
	if dst == "" && dstIP != "" {
		dst = dstIP
	}

	proto := strings.ToLower(strings.TrimSpace(rec.Protocol))
	if proto == "" {
		proto = strings.ToLower(strings.TrimSpace(rec.Proto))
	}
	if proto == "" {
		proto = "tcp"
	}

	conns := rec.Connections
	if conns <= 0 {
		conns = rec.Packets
	}
	if conns <= 0 {
		conns = 1
	}

	var obsTime time.Time
	if !rec.ObservedAt.IsZero() {
		obsTime = rec.ObservedAt.UTC()
	} else if rec.Timestamp != "" {
		parsed, err := timeutil.ParseTimestamp(rec.Timestamp)
		if err == nil {
			obsTime = parsed.UTC()
		}
	} else if rec.TimeStr != "" {
		parsed, err := timeutil.ParseTimestamp(rec.TimeStr)
		if err == nil {
			obsTime = parsed.UTC()
		}
	}

	if obsTime.IsZero() {
		return core.Observation{}, errors.New("flow record requires a valid RFC3339 timestamp; capture time cannot be inferred")
	}

	return core.Observation{
		DeviceID:    devID,
		Destination: dst,
		Protocol:    proto,
		Bytes:       rec.Bytes,
		Connections: conns,
		ObservedAt:  obsTime,
	}, nil
}

func (c *FlowLogCollector) parseCSV(ctx context.Context, r io.Reader) ([]core.Observation, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1 // Allow variable fields
	reader.TrimLeadingSpace = true

	headers, err := reader.Read()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, ErrNoObservations
		}
		return nil, fmt.Errorf("read csv header: %w", err)
	}

	headerMap := make(map[string]int)
	for idx, h := range headers {
		headerMap[strings.ToLower(strings.TrimSpace(h))] = idx
	}

	var list []core.Observation
	lineNum := 1

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		record, err := reader.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, fmt.Errorf("read csv row %d: %w", lineNum, err)
		}
		lineNum++

		obs, err := c.convertCSVRecord(record, headerMap)
		if err != nil {
			return nil, err
		}
		list = append(list, obs)
	}

	return list, nil
}

func (c *FlowLogCollector) convertCSVRecord(record []string, headerMap map[string]int) (core.Observation, error) {
	get := func(names ...string) string {
		for _, name := range names {
			if idx, ok := headerMap[name]; ok && idx < len(record) {
				val := strings.TrimSpace(record[idx])
				if val != "" {
					return val
				}
			}
		}
		return ""
	}

	devID := get("deviceid", "device_id", "src_ip", "srcip", "source")
	dst := get("destination", "dst_ip", "dstip", "dest")
	proto := strings.ToLower(get("protocol", "proto"))
	bytesStr := get("bytes", "octets", "byte_count")
	connsStr := get("connections", "conns", "packets", "pkts")
	timeStr := get("timestamp", "time", "date", "observedat", "observed_at")

	if net.ParseIP(devID) != nil {
		devID = c.mapper.ResolveDevice(devID, "")
	} else if devID != "" && c.mapper.IsLocal(devID) {
		devID = c.mapper.ResolveDevice(devID, "")
	}

	if proto == "" {
		proto = "tcp"
	}

	var bytesCount int64
	if bytesStr != "" {
		parsed, err := strconv.ParseInt(bytesStr, 10, 64)
		if err == nil {
			bytesCount = parsed
		}
	}

	var connsCount int = 1
	if connsStr != "" {
		parsed, err := strconv.Atoi(connsStr)
		if err == nil && parsed > 0 {
			connsCount = parsed
		}
	}

	var obsTime time.Time
	if timeStr != "" {
		parsed, err := timeutil.ParseTimestamp(timeStr)
		if err == nil {
			obsTime = parsed.UTC()
		}
	}
	if obsTime.IsZero() {
		return core.Observation{}, errors.New("flow record requires a valid RFC3339 timestamp; capture time cannot be inferred")
	}

	return core.Observation{
		DeviceID:    devID,
		Destination: dst,
		Protocol:    proto,
		Bytes:       bytesCount,
		Connections: connsCount,
		ObservedAt:  obsTime,
	}, nil
}

func (c *FlowLogCollector) parseNetFlowV5(ctx context.Context, r io.Reader) ([]core.Observation, error) {
	headerBuf := make([]byte, 24)
	if _, err := io.ReadFull(r, headerBuf); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, ErrNoObservations
		}
		return nil, fmt.Errorf("read netflow v5 header: %w", err)
	}

	version := binary.BigEndian.Uint16(headerBuf[0:2])
	if version != 5 {
		return nil, fmt.Errorf("expected netflow v5, got version %d", version)
	}

	count := binary.BigEndian.Uint16(headerBuf[2:4])
	if count == 0 {
		return nil, ErrNoObservations
	}

	unixSecs := binary.BigEndian.Uint32(headerBuf[8:12])
	unixNsecs := binary.BigEndian.Uint32(headerBuf[12:16])
	flowTime := time.Unix(int64(unixSecs), int64(unixNsecs)).UTC()

	var observations []core.Observation
	recordBuf := make([]byte, 48)

	for i := 0; i < int(count); i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		if _, err := io.ReadFull(r, recordBuf); err != nil {
			return nil, fmt.Errorf("read netflow v5 record %d: %w", i, err)
		}

		srcIP := net.IP(recordBuf[0:4]).String()
		dstIP := net.IP(recordBuf[4:8]).String()
		pkts := binary.BigEndian.Uint32(recordBuf[16:20])
		octets := binary.BigEndian.Uint32(recordBuf[20:24])
		dstPort := binary.BigEndian.Uint16(recordBuf[34:36])
		protoNum := recordBuf[38]

		protoName := resolveProtocol(protoNum, []byte{0, 0, byte(dstPort >> 8), byte(dstPort)})

		deviceID, destination := attributeIPEndpoints(c.mapper, srcIP, dstIP)
		if deviceID == "" || destination == "" {
			continue
		}

		conns := int(pkts)
		if conns <= 0 {
			conns = 1
		}

		observations = append(observations, core.Observation{
			DeviceID:    deviceID,
			Destination: destination,
			Protocol:    protoName,
			Bytes:       int64(octets),
			Connections: conns,
			ObservedAt:  flowTime,
		})
	}

	return observations, nil
}

func attributeIPEndpoints(m *DeviceMapper, srcIP, dstIP string) (deviceID, destination string) {
	srcIsLocal := m.IsLocal(srcIP)
	dstIsLocal := m.IsLocal(dstIP)

	if srcIsLocal && !dstIsLocal {
		return m.ResolveDevice(srcIP, ""), dstIP
	}
	if dstIsLocal && !srcIsLocal {
		return m.ResolveDevice(dstIP, ""), srcIP
	}
	if srcIsLocal && dstIsLocal {
		return m.ResolveDevice(srcIP, ""), m.ResolveDevice(dstIP, "")
	}
	// Neither endpoint is local; external/public IPs must not be classified as devices.
	return "", ""
}

func (c *FlowLogCollector) attributeEndpoints(srcIP, dstIP string) (deviceID, destination string) {
	return attributeIPEndpoints(c.mapper, srcIP, dstIP)
}

func (c *FlowLogCollector) aggregate(raw []core.Observation) []core.Observation {
	// Aggregate only records at the same instant; retain historical timing.
	type aggKey struct {
		observedAt  time.Time
		deviceID    string
		destination string
		protocol    string
	}
	type aggVal struct {
		bytes       int64
		connections int
		latestTime  time.Time
	}

	aggregates := make(map[aggKey]*aggVal)

	for _, obs := range raw {
		key := aggKey{
			observedAt:  obs.ObservedAt.UTC(),
			deviceID:    obs.DeviceID,
			destination: obs.Destination,
			protocol:    obs.Protocol,
		}

		entry, ok := aggregates[key]
		if !ok {
			entry = &aggVal{
				latestTime: obs.ObservedAt,
			}
			aggregates[key] = entry
		}
		entry.bytes += obs.Bytes
		entry.connections += obs.Connections
		if obs.ObservedAt.After(entry.latestTime) {
			entry.latestTime = obs.ObservedAt
		}
	}

	results := make([]core.Observation, 0, len(aggregates))
	for k, v := range aggregates {
		results = append(results, core.Observation{
			DeviceID:    k.deviceID,
			Destination: k.destination,
			Protocol:    k.protocol,
			Bytes:       v.bytes,
			Connections: v.connections,
			ObservedAt:  v.latestTime,
		})
	}

	// Deterministic sorting: by DeviceID, Destination, Protocol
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

	return results
}
