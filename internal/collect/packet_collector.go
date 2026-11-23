package collect

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"sync/atomic"
	"time"

	"project-sentinel/internal/cleanup"
	"project-sentinel/internal/core"
)

// PacketReaderProvider produces an io.Reader containing packet capture data.
type PacketReaderProvider func(ctx context.Context) (io.Reader, error)

// PacketCollectorOption configures a PacketCollector.
type PacketCollectorOption func(*PacketCollector)

// PacketCollector captures network metadata from raw packet streams or PCAP files
// and aggregates them into normalized core.Observation slices.
type PacketCollector struct {
	activeBuffer  atomic.Pointer[StreamingBuffer]
	flushFailures atomic.Uint64
	resetAfter    atomic.Int64
	dnsQuestions  map[string]dnsQuestion
	observer      func(PacketContext)
	timeBuckets   bool
	provider      PacketReaderProvider
	mapper        *DeviceMapper
	decoder       *PCAPDecoder
}

// WithDeviceMapper sets a custom DeviceMapper for device identification.
func WithDeviceMapper(m *DeviceMapper) PacketCollectorOption {
	return func(c *PacketCollector) {
		if m != nil {
			c.mapper = m
		}
	}
}

// NewPacketCollector creates a PacketCollector from a reader provider.
func NewPacketCollector(provider PacketReaderProvider, opts ...PacketCollectorOption) *PacketCollector {
	c := &PacketCollector{
		provider: provider,
		mapper:   NewDeviceMapper(),
		decoder:  NewPCAPDecoder(),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// NewPacketCollectorFromReader creates a collector that reads from a static io.Reader.
func NewPacketCollectorFromReader(r io.Reader, opts ...PacketCollectorOption) *PacketCollector {
	return NewPacketCollector(func(ctx context.Context) (io.Reader, error) {
		return r, nil
	}, opts...)
}

// MalformedPackets returns the count of malformed packets detected and dropped.
func (c *PacketCollector) MalformedPackets() uint64 {
	if c == nil || c.decoder == nil {
		return 0
	}
	return c.decoder.MalformedPackets()
}

// Collect reads packet metadata from the configured source, aggregates conversations,
// and returns validated core observations.
func (c *PacketCollector) Collect(ctx context.Context) ([]core.Observation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.provider == nil {
		return nil, errors.New("packet reader provider is required")
	}

	reader, err := c.provider(ctx)
	if err != nil {
		return nil, fmt.Errorf("open packet stream: %w", err)
	}
	if reader == nil {
		return nil, ErrNoObservations
	}
	if closer, ok := reader.(io.Closer); ok {
		defer cleanup.Close(closer)
	}

	rawObservations, err := c.parsePCAP(ctx, reader)
	if err != nil {
		return nil, err
	}

	if len(rawObservations) == 0 {
		return nil, ErrNoObservations
	}

	if err := ValidateObservations(rawObservations); err != nil {
		return nil, err
	}
	return rawObservations, nil
}

func (c *PacketCollector) parsePCAP(ctx context.Context, r io.Reader) ([]core.Observation, error) {
	header, err := readPCAPHeader(r)
	if err != nil {
		return nil, err
	}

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

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		pktTime, origLen, pktData, err := readPCAPPacket(r, header)
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, fmt.Errorf("read pcap packet header: %w", err)
		}

		srcIP, dstIP, srcMAC, dstMAC, protocol, bytesTransferred := c.parsePacketPayload(header.linkType, pktData, origLen)
		if srcIP == "" || dstIP == "" {
			// Skip unsupported layer 3 frames or malformed frames (already counted in decoder)
			continue
		}

		deviceID, destination := c.attributeEndpoints(srcIP, dstIP, srcMAC, dstMAC)
		if deviceID == "" || destination == "" {
			continue
		}

		key := aggKey{
			observedAt:  pktTime.UTC(),
			deviceID:    deviceID,
			destination: destination,
			protocol:    protocol,
		}

		entry, ok := aggregates[key]
		if !ok {
			entry = &aggVal{
				latestTime: pktTime,
			}
			aggregates[key] = entry
		}
		entry.bytes += bytesTransferred
		entry.connections++
		if pktTime.After(entry.latestTime) {
			entry.latestTime = pktTime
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

	return results, nil
}

func (c *PacketCollector) parsePacketPayload(linkType uint32, data []byte, origLen int64) (srcIP, dstIP, srcMAC, dstMAC, proto string, bytesCount int64) {
	if c.decoder == nil {
		c.decoder = NewPCAPDecoder()
	}
	pkt, err := c.decoder.DecodePayload(linkType, data, origLen)
	if err != nil || !pkt.Valid {
		return "", "", "", "", "", 0
	}
	return pkt.SrcIP, pkt.DstIP, pkt.SrcMAC, pkt.DstMAC, pkt.Protocol, pkt.BytesCount
}

func (c *PacketCollector) attributeEndpoints(srcIP, dstIP, srcMAC, dstMAC string) (deviceID, destination string) {
	srcIsLocal := c.mapper.IsLocal(srcIP)
	dstIsLocal := c.mapper.IsLocal(dstIP)

	if srcIsLocal && !dstIsLocal {
		// Outbound traffic from monitored network
		return c.mapper.ResolveDevice(srcIP, srcMAC), dstIP
	}

	if dstIsLocal && !srcIsLocal {
		// Inbound traffic to monitored network
		return c.mapper.ResolveDevice(dstIP, dstMAC), srcIP
	}

	if srcIsLocal && dstIsLocal {
		// Local-to-local communication (e.g. laptop talking to local printer)
		return c.mapper.ResolveDevice(srcIP, srcMAC), c.mapper.ResolveDevice(dstIP, dstMAC)
	}

	// Neither endpoint belongs to the monitored LAN. Never invent a device
	// identity for an external source or broadcast-only transit record.
	return "", ""
}
