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
	"sort"
	"strconv"
	"strings"
	"time"

	"project-sentinel/internal/core"
)

// FlowReaderProvider produces an io.Reader containing flow log data.
type FlowReaderProvider func(ctx context.Context) (io.Reader, error)

// FlowLogCollectorOption configures a FlowLogCollector.
type FlowLogCollectorOption func(*FlowLogCollector)

// FlowLogFormat represents the supported format of a flow log stream.
type FlowLogFormat string

const (
	// FormatAuto automatically detects JSON, CSV, or NetFlow v5.
	FormatAuto FlowLogFormat = "auto"
	// FormatJSON indicates line-delimited JSON flow records.
	FormatJSON FlowLogFormat = "json"
	// FormatCSV indicates comma-separated flow records.
	FormatCSV FlowLogFormat = "csv"
	// FormatNetFlowV5 indicates Cisco/OpenWrt NetFlow v5 binary datagrams.
	FormatNetFlowV5 FlowLogFormat = "netflow5"
)

// FlowLogCollector parses router flow logs (JSON, CSV, or NetFlow v5 datagrams)
// into normalized core.Observation slices.
type FlowLogCollector struct {
	provider FlowReaderProvider
	format   FlowLogFormat
	mapper   *DeviceMapper
}

// WithFlowFormat sets the expected log format.
func WithFlowFormat(f FlowLogFormat) FlowLogCollectorOption {
	return func(c *FlowLogCollector) {
		c.format = f
	}
}

// WithFlowDeviceMapper sets a custom DeviceMapper for device resolution.
func WithFlowDeviceMapper(m *DeviceMapper) FlowLogCollectorOption {
	return func(c *FlowLogCollector) {
		if m != nil {
			c.mapper = m
		}
	}
}

// NewFlowLogCollector creates a collector with the given reader provider and options.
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

// Collect reads flow records from the configured source, normalizes and aggregates them.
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
		defer closer.Close()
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
	SrcIP       string    `json:"src_ip"`
	Destination string    `json:"destination"`
	DstIP       string    `json:"dst_ip"`
	Protocol    string    `json:"protocol"`
	Proto       string    `json:"proto"`
	Bytes       int64     `json:"bytes"`
	Connections int       `json:"connections"`
	Packets     int       `json:"packets"`
	ObservedAt  time.Time `json:"observedAt"`
	Timestamp   string    `json:"timestamp"`
	TimeStr     string    `json:"time"`
}

func (c *FlowLogCollector) parseJSON(ctx context.Context, r io.Reader) ([]core.Observation, error) {
	scanner := bufio.NewScanner(r)
	var list []core.Observation

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		// Handle possible array element syntax (e.g. leading [ or trailing ,)
		line = strings.TrimPrefix(line, "[")
		line = strings.TrimSuffix(line, "]")
		line = strings.TrimSuffix(line, ",")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		var rec jsonFlowRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			return nil, fmt.Errorf("unmarshal flow json: %w", err)
		}

		obs, err := c.convertJSONRecord(rec)
		if err != nil {
			return nil, err
		}
		list = append(list, obs)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read flow stream: %w", err)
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
		parsed, err := time.Parse(time.RFC3339, rec.Timestamp)
		if err == nil {
			obsTime = parsed.UTC()
		}
	} else if rec.TimeStr != "" {
		parsed, err := time.Parse(time.RFC3339, rec.TimeStr)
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
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read csv row: %w", err)
		}
		if len(record) == 0 {
			continue
		}

		obs, err := c.convertCSVRow(headerMap, record)
		if err != nil {
			return nil, err
		}
		list = append(list, obs)
	}

	return list, nil
}

func (c *FlowLogCollector) convertCSVRow(headerMap map[string]int, row []string) (core.Observation, error) {
	getField := func(names ...string) string {
		for _, name := range names {
			if idx, ok := headerMap[name]; ok && idx < len(row) {
				return strings.TrimSpace(row[idx])
			}
		}
		return ""
	}

	devID := getField("deviceid", "device_id", "src_ip", "source_ip", "srcip")
	srcIP := getField("src_ip", "source_ip", "srcip")
	dst := getField("destination", "dst_ip", "destination_ip", "dstip")
	proto := strings.ToLower(getField("protocol", "proto"))
	bytesStr := getField("bytes", "octets", "total_bytes")
	connsStr := getField("connections", "packets", "flows", "count")
	timeStr := getField("observedat", "timestamp", "time", "date")

	if devID == "" && srcIP != "" {
		devID = c.mapper.ResolveDevice(srcIP, "")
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
		parsed, err := time.Parse(time.RFC3339, timeStr)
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

		deviceID, destination := c.attributeEndpoints(srcIP, dstIP)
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

func (c *FlowLogCollector) attributeEndpoints(srcIP, dstIP string) (deviceID, destination string) {
	srcIsLocal := c.mapper.IsLocal(srcIP)
	dstIsLocal := c.mapper.IsLocal(dstIP)

	if srcIsLocal && !dstIsLocal {
		return c.mapper.ResolveDevice(srcIP, ""), dstIP
	}
	if dstIsLocal && !srcIsLocal {
		return c.mapper.ResolveDevice(dstIP, ""), srcIP
	}
	if srcIsLocal && dstIsLocal {
		return c.mapper.ResolveDevice(srcIP, ""), c.mapper.ResolveDevice(dstIP, "")
	}
	return c.mapper.ResolveDevice(srcIP, ""), dstIP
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
			entry = &aggVal{latestTime: obs.ObservedAt}
			aggregates[key] = entry
		}
		entry.bytes += obs.Bytes
		entry.connections += obs.Connections
		if obs.ObservedAt.After(entry.latestTime) {
			entry.latestTime = obs.ObservedAt
		}
	}

	out := make([]core.Observation, 0, len(aggregates))
	for k, v := range aggregates {
		out = append(out, core.Observation{
			DeviceID:    k.deviceID,
			Destination: k.destination,
			Protocol:    k.protocol,
			Bytes:       v.bytes,
			Connections: v.connections,
			ObservedAt:  v.latestTime,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].DeviceID != out[j].DeviceID {
			return out[i].DeviceID < out[j].DeviceID
		}
		if out[i].Destination != out[j].Destination {
			return out[i].Destination < out[j].Destination
		}
		if out[i].Protocol != out[j].Protocol {
			return out[i].Protocol < out[j].Protocol
		}
		return out[i].ObservedAt.Before(out[j].ObservedAt)
	})

	return out
}
