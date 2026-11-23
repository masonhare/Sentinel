package collect

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"time"

	"project-sentinel/internal/netutil"
)

// Standard PCAP and link-layer constants.
const (
	LinkTypeNull      uint32 = 0
	LinkTypeEthernet  uint32 = 1
	LinkTypeRawIPv4   uint32 = 12
	LinkTypeRaw       uint32 = 101
	LinkTypeLoopback  uint32 = 108
	LinkTypeLinuxSLL  uint32 = 113
	LinkTypeLinuxSLL2 uint32 = 276 // Linux Cooked Capture v2 (SLL2)

	linkTypeEthernet  = 1
	linkTypeRawIPv4   = 12
	linkTypeLinuxSLL  = 113
	linkTypeLinuxSLL2 = 276

	etherTypeIPv4 = 0x0800
	etherTypeIPv6 = 0x86dd
	etherTypeVLAN = 0x8100

	protoICMP   byte = 1
	protoTCP    byte = 6
	protoUDP    byte = 17
	protoICMPv6 byte = 58
)

// ErrMalformedPacket indicates a frame that failed defensive length, header, or option checks.
var ErrMalformedPacket = errors.New("malformed packet")

// pcapHeader describes the global PCAP file header.
type pcapHeader struct {
	byteOrder binary.ByteOrder
	nanoSec   bool
	linkType  uint32
}

// DecodedPacket holds decoded endpoints, protocol, and transferred byte count.
type DecodedPacket struct {
	SrcIP      string
	DstIP      string
	SrcMAC     string
	DstMAC     string
	Protocol   string
	BytesCount int64
	Valid      bool
}

// PCAPDecoder performs defensive, zero-panic decoding of packet slices and link types.
type PCAPDecoder struct {
	malformedPackets atomic.Uint64
}

// NewPCAPDecoder constructs a defensive packet decoder.
func NewPCAPDecoder() *PCAPDecoder {
	return &PCAPDecoder{}
}

// MalformedPackets returns the total count of malformed frames cleanly rejected.
func (d *PCAPDecoder) MalformedPackets() uint64 {
	if d == nil {
		return 0
	}
	return d.malformedPackets.Load()
}

// RecordMalformed increments the malformed packet telemetry counter.
func (d *PCAPDecoder) RecordMalformed() {
	if d != nil {
		d.malformedPackets.Add(1)
	}
}

// ResetMalformed resets the malformed packet telemetry counter.
func (d *PCAPDecoder) ResetMalformed() {
	if d != nil {
		d.malformedPackets.Store(0)
	}
}

// readPCAPHeader parses a 24-byte PCAP file header with validation.
func readPCAPHeader(r io.Reader) (*pcapHeader, error) {
	headerBuf := make([]byte, 24)
	if _, err := io.ReadFull(r, headerBuf); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, ErrNoObservations
		}
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, fmt.Errorf("truncated pcap global header: %w", err)
		}
		return nil, fmt.Errorf("read pcap global header: %w", err)
	}

	header := &pcapHeader{}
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
		return nil, fmt.Errorf("pcapng format is not supported; export or convert to classic pcap format (e.g. using editcap -F pcap)")
	default:
		return nil, fmt.Errorf("unsupported pcap magic bytes: 0x%02x 0x%02x 0x%02x 0x%02x (expected classic pcap)",
			headerBuf[0], headerBuf[1], headerBuf[2], headerBuf[3])
	}

	header.linkType = header.byteOrder.Uint32(headerBuf[20:24])
	return header, nil
}

// readPCAPPacket parses a single PCAP packet header and payload slice.
func readPCAPPacket(r io.Reader, h *pcapHeader) (time.Time, int64, []byte, error) {
	hdr := make([]byte, 16)
	if _, err := io.ReadFull(r, hdr); err != nil {
		return time.Time{}, 0, nil, err
	}

	sec := int64(h.byteOrder.Uint32(hdr[0:4]))
	subsec := int64(h.byteOrder.Uint32(hdr[4:8]))
	capLen := int(h.byteOrder.Uint32(hdr[8:12]))
	origLen := int64(h.byteOrder.Uint32(hdr[12:16]))

	// Defensive bounds on capLen
	if capLen < 0 || capLen > 65535 {
		return time.Time{}, 0, nil, fmt.Errorf("invalid pcap packet length %d: %w", capLen, ErrMalformedPacket)
	}

	data := make([]byte, capLen)
	if _, err := io.ReadFull(r, data); err != nil {
		return time.Time{}, 0, nil, fmt.Errorf("read packet data: %w", err)
	}

	var t time.Time
	if h.nanoSec {
		t = time.Unix(sec, subsec).UTC()
	} else {
		t = time.Unix(sec, subsec*1000).UTC()
	}

	return t, origLen, data, nil
}

// DecodePayload parses an arbitrary frame safely according to its link type.
// If the frame is malformed or truncated, it increments the malformed packet counter
// and returns an error without panicking.
func (d *PCAPDecoder) DecodePayload(linkType uint32, data []byte, origLen int64) (DecodedPacket, error) {
	if origLen < int64(len(data)) {
		origLen = int64(len(data))
	}

	switch linkType {
	case LinkTypeEthernet:
		return d.decodeEthernet(data, origLen)
	case LinkTypeLinuxSLL:
		return d.decodeLinuxSLL(data, origLen)
	case LinkTypeLinuxSLL2:
		return d.decodeLinuxSLL2(data, origLen)
	case LinkTypeNull, LinkTypeLoopback:
		return d.decodeLoopback(data, origLen)
	case LinkTypeRawIPv4:
		return d.parseIPv4(data, "", "", origLen)
	case LinkTypeRaw:
		return d.decodeRawIP(data, origLen)
	default:
		d.RecordMalformed()
		return DecodedPacket{}, fmt.Errorf("unsupported link type %d: %w", linkType, ErrMalformedPacket)
	}
}

func (d *PCAPDecoder) decodeEthernet(data []byte, origLen int64) (DecodedPacket, error) {
	if len(data) < 14 {
		d.RecordMalformed()
		return DecodedPacket{}, ErrMalformedPacket
	}

	dstMAC := netutil.MAC(data[0:6])
	srcMAC := netutil.MAC(data[6:12])
	etherType := binary.BigEndian.Uint16(data[12:14])
	offset := 14

	// Handle 802.1Q VLAN tag
	if etherType == etherTypeVLAN {
		if len(data) < 18 {
			d.RecordMalformed()
			return DecodedPacket{}, ErrMalformedPacket
		}
		etherType = binary.BigEndian.Uint16(data[16:18])
		offset = 18
	}

	switch etherType {
	case etherTypeIPv4:
		return d.parseIPv4(data[offset:], srcMAC, dstMAC, origLen)
	case etherTypeIPv6:
		return d.parseIPv6(data[offset:], srcMAC, dstMAC, origLen)
	default:
		return DecodedPacket{}, nil
	}
}

func (d *PCAPDecoder) decodeLinuxSLL(data []byte, origLen int64) (DecodedPacket, error) {
	if len(data) < 16 {
		d.RecordMalformed()
		return DecodedPacket{}, ErrMalformedPacket
	}

	llAddrLen := binary.BigEndian.Uint16(data[4:6])
	var srcMAC string
	if llAddrLen == 6 && len(data) >= 12 {
		srcMAC = netutil.MAC(data[6:12])
	}

	proto := binary.BigEndian.Uint16(data[14:16])
	payload := data[16:]

	switch proto {
	case etherTypeIPv4:
		return d.parseIPv4(payload, srcMAC, "", origLen)
	case etherTypeIPv6:
		return d.parseIPv6(payload, srcMAC, "", origLen)
	default:
		return DecodedPacket{}, nil
	}
}

// decodeLinuxSLL2 parses Linux Cooked Capture v2 (LINKTYPE_LINUX_SLL2 = 276).
// Header format (20 bytes):
// - 0..1: Protocol (EtherType)
// - 2..3: Reserved
// - 4..7: Interface index
// - 8..9: ARPHRD type
// - 10: Packet type
// - 11: Link layer address length
// - 12..19: Link layer address (MAC at 12..18 if length == 6)
// - 20+: L3 payload
func (d *PCAPDecoder) decodeLinuxSLL2(data []byte, origLen int64) (DecodedPacket, error) {
	if len(data) < 20 {
		d.RecordMalformed()
		return DecodedPacket{}, ErrMalformedPacket
	}

	proto := binary.BigEndian.Uint16(data[0:2])
	llAddrLen := data[11]
	var srcMAC string
	if llAddrLen == 6 {
		srcMAC = netutil.MAC(data[12:18])
	}

	payload := data[20:]

	switch proto {
	case etherTypeIPv4:
		return d.parseIPv4(payload, srcMAC, "", origLen)
	case etherTypeIPv6:
		return d.parseIPv6(payload, srcMAC, "", origLen)
	default:
		return DecodedPacket{}, nil
	}
}

func (d *PCAPDecoder) decodeLoopback(data []byte, origLen int64) (DecodedPacket, error) {
	if len(data) < 4 {
		d.RecordMalformed()
		return DecodedPacket{}, ErrMalformedPacket
	}
	payload := data[4:]
	return d.decodeRawIP(payload, origLen)
}

func (d *PCAPDecoder) decodeRawIP(data []byte, origLen int64) (DecodedPacket, error) {
	if len(data) == 0 {
		d.RecordMalformed()
		return DecodedPacket{}, ErrMalformedPacket
	}
	ver := data[0] >> 4
	switch ver {
	case 4:
		return d.parseIPv4(data, "", "", origLen)
	case 6:
		return d.parseIPv6(data, "", "", origLen)
	default:
		d.RecordMalformed()
		return DecodedPacket{}, ErrMalformedPacket
	}
}

func (d *PCAPDecoder) parseIPv4(data []byte, srcMAC, dstMAC string, bytesCount int64) (DecodedPacket, error) {
	if len(data) < 20 {
		d.RecordMalformed()
		return DecodedPacket{}, ErrMalformedPacket
	}
	version := data[0] >> 4
	if version != 4 {
		d.RecordMalformed()
		return DecodedPacket{}, ErrMalformedPacket
	}

	ihl := int(data[0]&0x0f) * 4
	if ihl < 20 || len(data) < ihl {
		d.RecordMalformed()
		return DecodedPacket{}, ErrMalformedPacket
	}

	totalLen := int(binary.BigEndian.Uint16(data[2:4]))
	if totalLen > 0 && totalLen < ihl {
		d.RecordMalformed()
		return DecodedPacket{}, ErrMalformedPacket
	}

	protocolNum := data[9]
	srcIP := net.IP(data[12:16]).String()
	dstIP := net.IP(data[16:20]).String()

	l4Data := data[ihl:]
	protoName, err := d.resolveProtocolDefensive(protocolNum, l4Data)
	if err != nil {
		return DecodedPacket{}, err
	}

	return DecodedPacket{
		SrcIP:      srcIP,
		DstIP:      dstIP,
		SrcMAC:     srcMAC,
		DstMAC:     dstMAC,
		Protocol:   protoName,
		BytesCount: bytesCount,
		Valid:      true,
	}, nil
}

func (d *PCAPDecoder) parseIPv6(data []byte, srcMAC, dstMAC string, bytesCount int64) (DecodedPacket, error) {
	if len(data) < 40 {
		d.RecordMalformed()
		return DecodedPacket{}, ErrMalformedPacket
	}
	version := data[0] >> 4
	if version != 6 {
		d.RecordMalformed()
		return DecodedPacket{}, ErrMalformedPacket
	}

	nextHeader := data[6]
	srcIP := net.IP(data[8:24]).String()
	dstIP := net.IP(data[24:40]).String()

	l4Data := data[40:]

	// Safely traverse IPv6 extension headers with bound
	maxHeaders := 8
	for isIPv6ExtensionHeader(nextHeader) && maxHeaders > 0 {
		maxHeaders--
		if len(l4Data) < 2 {
			d.RecordMalformed()
			return DecodedPacket{}, ErrMalformedPacket
		}
		nh := l4Data[0]
		hdrLen := int(l4Data[1]+1) * 8
		if nextHeader == 44 { // Fragment header is fixed 8 bytes
			hdrLen = 8
		}
		if len(l4Data) < hdrLen {
			d.RecordMalformed()
			return DecodedPacket{}, ErrMalformedPacket
		}
		nextHeader = nh
		l4Data = l4Data[hdrLen:]
	}

	protoName, err := d.resolveProtocolDefensive(nextHeader, l4Data)
	if err != nil {
		return DecodedPacket{}, err
	}

	return DecodedPacket{
		SrcIP:      srcIP,
		DstIP:      dstIP,
		SrcMAC:     srcMAC,
		DstMAC:     dstMAC,
		Protocol:   protoName,
		BytesCount: bytesCount,
		Valid:      true,
	}, nil
}

func isIPv6ExtensionHeader(h byte) bool {
	// Hop-by-Hop (0), Routing (43), Fragment (44), ESP (50), AH (51), Destination Options (60)
	return h == 0 || h == 43 || h == 44 || h == 50 || h == 51 || h == 60
}

func (d *PCAPDecoder) resolveProtocolDefensive(protocolNum byte, l4Data []byte) (string, error) {
	switch protocolNum {
	case protoTCP:
		if len(l4Data) < 20 {
			d.RecordMalformed()
			return "", ErrMalformedPacket
		}
		dataOffset := int(l4Data[12]>>4) * 4
		if dataOffset < 20 || len(l4Data) < dataOffset {
			d.RecordMalformed()
			return "", ErrMalformedPacket
		}

		// Defensively parse TCP options
		if dataOffset > 20 {
			opts := l4Data[20:dataOffset]
			idx := 0
			for idx < len(opts) {
				kind := opts[idx]
				if kind == 0 { // End of options list
					break
				}
				if kind == 1 { // NOP padding
					idx++
					continue
				}
				if idx+1 >= len(opts) {
					// Truncated option header
					d.RecordMalformed()
					return "", ErrMalformedPacket
				}
				optLen := int(opts[idx+1])
				if optLen < 2 || idx+optLen > len(opts) {
					// Corrupt option length would cause loop or memory overflow
					d.RecordMalformed()
					return "", ErrMalformedPacket
				}
				idx += optLen
			}
		}

		dstPort := binary.BigEndian.Uint16(l4Data[2:4])
		srcPort := binary.BigEndian.Uint16(l4Data[0:2])
		if name := classifyPort(dstPort); name != "" {
			return name, nil
		}
		if name := classifyPort(srcPort); name != "" {
			return name, nil
		}
		return "tcp", nil

	case protoUDP:
		if len(l4Data) < 8 {
			d.RecordMalformed()
			return "", ErrMalformedPacket
		}
		udpLen := binary.BigEndian.Uint16(l4Data[4:6])
		if udpLen < 8 {
			d.RecordMalformed()
			return "", ErrMalformedPacket
		}
		dstPort := binary.BigEndian.Uint16(l4Data[2:4])
		srcPort := binary.BigEndian.Uint16(l4Data[0:2])
		if name := classifyPort(dstPort); name != "" {
			return name, nil
		}
		if name := classifyPort(srcPort); name != "" {
			return name, nil
		}
		return "udp", nil

	case protoICMP:
		if len(l4Data) < 4 {
			d.RecordMalformed()
			return "", ErrMalformedPacket
		}
		return "icmp", nil

	case protoICMPv6:
		if len(l4Data) < 4 {
			d.RecordMalformed()
			return "", ErrMalformedPacket
		}
		return "icmpv6", nil

	default:
		return fmt.Sprintf("proto-%d", protocolNum), nil
	}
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
