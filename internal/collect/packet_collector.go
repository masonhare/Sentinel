package collect

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"project-sentinel/internal/cleanup"
	"project-sentinel/internal/netutil"
	"sort"
	"sync/atomic"
	"time"

	"project-sentinel/internal/core"
)

const (
	linkTypeEthernet = 1
	linkTypeRawIPv4  = 12
	linkTypeLinuxSLL = 113

	etherTypeIPv4 = 0x0800
	etherTypeIPv6 = 0x86dd
	etherTypeVLAN = 0x8100

	protoICMP   = 1
	protoTCP    = 6
	protoUDP    = 17
	protoICMPv6 = 58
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

type pcapHeader struct {
	byteOrder binary.ByteOrder
	nanoSec   bool
	linkType  uint32
}

func readPCAPHeader(r io.Reader) (pcapHeader, error) {
	headerBuf := make([]byte, 24)
	if _, err := io.ReadFull(r, headerBuf); err != nil {
		if errors.Is(err, io.EOF) {
			return pcapHeader{}, ErrNoObservations
		}
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return pcapHeader{}, fmt.Errorf("truncated pcap global header: %w", err)
		}
		return pcapHeader{}, fmt.Errorf("read pcap global header: %w", err)
	}

	var header pcapHeader

	// Detect endianness and timestamp resolution from magic bytes
	switch {
	case headerBuf[0] == 0xa1 && headerBuf[1] == 0xb2 && headerBuf[2] == 0xc3 && headerBuf[3] == 0xd4:
		header.byteOrder = binary.BigEndian
		header.nanoSec = false
	case headerBuf[0] == 0xd4 && headerBuf[1] == 0xc3 && headerBuf[2] == 0xb2 && headerBuf[3] == 0xa1:
		header.byteOrder = binary.LittleEndian
		header.nanoSec = false
	case headerBuf[0] == 0xa1 && headerBuf[1] == 0xb2 && headerBuf[2] == 0x3c && headerBuf[3] == 0x4d:
		header.byteOrder = binary.BigEndian
		header.nanoSec = true
	case headerBuf[0] == 0x4d && headerBuf[1] == 0x3c && headerBuf[2] == 0xb2 && headerBuf[3] == 0xa1:
		header.byteOrder = binary.LittleEndian
		header.nanoSec = true
	case headerBuf[0] == 0x0a && headerBuf[1] == 0x0d && headerBuf[2] == 0x0d && headerBuf[3] == 0x0a:
		return pcapHeader{}, fmt.Errorf("pcapng format is not supported; export or convert to classic pcap format (e.g. using editcap -F pcap)")
	default:
		return pcapHeader{}, fmt.Errorf("unsupported pcap magic bytes: 0x%02x 0x%02x 0x%02x 0x%02x (expected classic pcap)",
			headerBuf[0], headerBuf[1], headerBuf[2], headerBuf[3])
	}

	header.linkType = header.byteOrder.Uint32(headerBuf[20:24])
	return header, nil
}

func readPCAPPacket(r io.Reader, header pcapHeader) (time.Time, uint32, []byte, error) {
	pktHdrBuf := make([]byte, 16)
	if _, err := io.ReadFull(r, pktHdrBuf); err != nil {
		return time.Time{}, 0, nil, err
	}

	tsSec := header.byteOrder.Uint32(pktHdrBuf[0:4])
	tsSubSec := header.byteOrder.Uint32(pktHdrBuf[4:8])
	inclLen := header.byteOrder.Uint32(pktHdrBuf[8:12])
	origLen := header.byteOrder.Uint32(pktHdrBuf[12:16])

	var pktTime time.Time
	if header.nanoSec {
		pktTime = time.Unix(int64(tsSec), int64(tsSubSec)).UTC()
	} else {
		pktTime = time.Unix(int64(tsSec), int64(tsSubSec)*1000).UTC()
	}

	if inclLen > 65535 {
		return time.Time{}, 0, nil, fmt.Errorf("packet length %d exceeds safety limit", inclLen)
	}

	pktData := make([]byte, inclLen)
	if _, err := io.ReadFull(r, pktData); err != nil {
		return time.Time{}, 0, nil, fmt.Errorf("read packet payload: %w", err)
	}

	return pktTime, origLen, pktData, nil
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
			// Skip unsupported layer 3 frames (e.g. non-IP packets like ARP, STP)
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

func (c *PacketCollector) parsePacketPayload(linkType uint32, data []byte, origLen uint32) (srcIP, dstIP, srcMAC, dstMAC, proto string, bytesCount int64) {
	bytesCount = int64(origLen)
	if bytesCount <= 0 {
		bytesCount = int64(len(data))
	}

	var ipPayload []byte
	var etherType uint16

	switch linkType {
	case linkTypeEthernet:
		if len(data) < 14 {
			return "", "", "", "", "", 0
		}
		dstMAC = netutil.MAC(data[0:6])
		srcMAC = netutil.MAC(data[6:12])
		etherType = binary.BigEndian.Uint16(data[12:14])
		offset := 14

		// Handle 802.1Q VLAN
		if etherType == etherTypeVLAN && len(data) >= 18 {
			etherType = binary.BigEndian.Uint16(data[16:18])
			offset = 18
		}
		ipPayload = data[offset:]

	case linkTypeLinuxSLL:
		// Linux cooked capture v1 has 16-byte header
		if len(data) < 16 {
			return "", "", "", "", "", 0
		}
		etherType = binary.BigEndian.Uint16(data[14:16])
		ipPayload = data[16:]

	case 0, 108: // BSD/Npcap loopback family header, host or network byte order.
		if len(data) < 5 {
			return "", "", "", "", "", 0
		}
		familyLE, familyBE := binary.LittleEndian.Uint32(data[:4]), binary.BigEndian.Uint32(data[:4])
		if familyLE != 2 && familyBE != 2 && familyLE != 23 && familyBE != 23 && familyLE != 24 && familyBE != 24 && familyLE != 28 && familyBE != 28 && familyLE != 30 && familyBE != 30 {
			return "", "", "", "", "", 0
		}
		ipPayload = data[4:]
		if ipPayload[0]>>4 == 4 {
			etherType = etherTypeIPv4
		} else if ipPayload[0]>>4 == 6 {
			etherType = etherTypeIPv6
		} else {
			return "", "", "", "", "", 0
		}
	case 101: // LINKTYPE_RAW uses the IP version nibble (IPv4 or IPv6).
		if len(data) == 0 {
			return "", "", "", "", "", 0
		}
		ipPayload = data
		if data[0]>>4 == 4 {
			etherType = etherTypeIPv4
		} else if data[0]>>4 == 6 {
			etherType = etherTypeIPv6
		}
	case linkTypeRawIPv4:
		etherType = etherTypeIPv4
		ipPayload = data

	default:
		return "", "", "", "", "", 0
	}

	switch etherType {
	case etherTypeIPv4:
		return parseIPv4(ipPayload, srcMAC, dstMAC, bytesCount)
	case etherTypeIPv6:
		return parseIPv6(ipPayload, srcMAC, dstMAC, bytesCount)
	default:
		return "", "", "", "", "", 0
	}
}

func parseIPv4(data []byte, srcMAC, dstMAC string, bytesCount int64) (srcIP, dstIP, sMAC, dMAC, proto string, bCount int64) {
	if len(data) < 20 {
		return "", "", "", "", "", 0
	}
	version := data[0] >> 4
	if version != 4 {
		return "", "", "", "", "", 0
	}
	ihl := int(data[0]&0x0f) * 4
	if len(data) < ihl {
		return "", "", "", "", "", 0
	}

	protocolNum := data[9]
	sIP := net.IP(data[12:16]).String()
	dIP := net.IP(data[16:20]).String()

	l4Data := data[ihl:]
	protoName := resolveProtocol(protocolNum, l4Data)

	return sIP, dIP, srcMAC, dstMAC, protoName, bytesCount
}

func parseIPv6(data []byte, srcMAC, dstMAC string, bytesCount int64) (srcIP, dstIP, sMAC, dMAC, proto string, bCount int64) {
	if len(data) < 40 {
		return "", "", "", "", "", 0
	}
	version := data[0] >> 4
	if version != 6 {
		return "", "", "", "", "", 0
	}

	nextHeader := data[6]
	sIP := net.IP(data[8:24]).String()
	dIP := net.IP(data[24:40]).String()

	l4Data := data[40:]
	protoName := resolveProtocol(nextHeader, l4Data)

	return sIP, dIP, srcMAC, dstMAC, protoName, bytesCount
}

func resolveProtocol(protocolNum byte, l4Data []byte) string {
	switch protocolNum {
	case protoTCP:
		if len(l4Data) >= 4 {
			dstPort := binary.BigEndian.Uint16(l4Data[2:4])
			srcPort := binary.BigEndian.Uint16(l4Data[0:2])
			if name := classifyPort(dstPort); name != "" {
				return name
			}
			if name := classifyPort(srcPort); name != "" {
				return name
			}
		}
		return "tcp"

	case protoUDP:
		if len(l4Data) >= 4 {
			dstPort := binary.BigEndian.Uint16(l4Data[2:4])
			srcPort := binary.BigEndian.Uint16(l4Data[0:2])
			if name := classifyPort(dstPort); name != "" {
				return name
			}
			if name := classifyPort(srcPort); name != "" {
				return name
			}
		}
		return "udp"

	case protoICMP:
		return "icmp"
	case protoICMPv6:
		return "icmpv6"
	default:
		return fmt.Sprintf("proto-%d", protocolNum)
	}
}

func classifyPort(port uint16) string {
	switch port {
	case 443, 8443:
		return "https"
	case 80, 8080:
		return "http"
	case 53:
		return "dns"
	case 22:
		return "ssh"
	case 554:
		return "rtsp"
	case 631:
		return "ipp"
	case 123:
		return "ntp"
	case 1883, 8883:
		return "mqtt"
	default:
		return ""
	}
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
