package collect

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func buildSyntheticPCAP(endian binary.ByteOrder, isNano bool, linkType uint32, packets [][]byte, packetTimes []time.Time) []byte {
	var buf bytes.Buffer

	// 24-byte global header
	var magic uint32
	if isNano {
		magic = 0xa1b23c4d
	} else {
		magic = 0xa1b2c3d4
	}

	_ = binary.Write(&buf, endian, magic)
	_ = binary.Write(&buf, endian, uint16(2)) // Version major
	_ = binary.Write(&buf, endian, uint16(4)) // Version minor
	_ = binary.Write(&buf, endian, int32(0))  // Thiszone
	_ = binary.Write(&buf, endian, uint32(0)) // Sigfigs
	_ = binary.Write(&buf, endian, uint32(65535))
	_ = binary.Write(&buf, endian, linkType)

	for i, pkt := range packets {
		t := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
		if i < len(packetTimes) {
			t = packetTimes[i]
		}

		sec := uint32(t.Unix())
		var subsec uint32
		if isNano {
			subsec = uint32(t.Nanosecond())
		} else {
			subsec = uint32(t.Nanosecond() / 1000)
		}

		_ = binary.Write(&buf, endian, sec)
		_ = binary.Write(&buf, endian, subsec)
		_ = binary.Write(&buf, endian, uint32(len(pkt))) // InclLen
		_ = binary.Write(&buf, endian, uint32(len(pkt))) // OrigLen
		buf.Write(pkt)
	}

	return buf.Bytes()
}

func makeEthernetIPv4TCP(srcIP, dstIP net.IP, srcPort, dstPort uint16, payloadLen int) []byte {
	eth := make([]byte, 14)
	copy(eth[0:6], []byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55})
	copy(eth[6:12], []byte{0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb})
	binary.BigEndian.PutUint16(eth[12:14], 0x0800) // IPv4

	ipLen := 20 + 20 + payloadLen
	ip := make([]byte, 20)
	ip[0] = 0x45 // Version 4, IHL 5
	binary.BigEndian.PutUint16(ip[2:4], uint16(ipLen))
	ip[9] = protoTCP
	copy(ip[12:16], srcIP.To4())
	copy(ip[16:20], dstIP.To4())

	tcp := make([]byte, 20)
	binary.BigEndian.PutUint16(tcp[0:2], srcPort)
	binary.BigEndian.PutUint16(tcp[2:4], dstPort)
	tcp[12] = 0x50 // Data offset 5 (20 bytes)

	payload := make([]byte, payloadLen)

	var full []byte
	full = append(full, eth...)
	full = append(full, ip...)
	full = append(full, tcp...)
	full = append(full, payload...)
	return full
}

func makeEthernetIPv4UDP(srcIP, dstIP net.IP, srcPort, dstPort uint16, payloadLen int) []byte {
	eth := make([]byte, 14)
	binary.BigEndian.PutUint16(eth[12:14], 0x0800)

	udpLen := 8 + payloadLen
	ipLen := 20 + udpLen
	ip := make([]byte, 20)
	ip[0] = 0x45
	binary.BigEndian.PutUint16(ip[2:4], uint16(ipLen))
	ip[9] = protoUDP
	copy(ip[12:16], srcIP.To4())
	copy(ip[16:20], dstIP.To4())

	udp := make([]byte, 8)
	binary.BigEndian.PutUint16(udp[0:2], srcPort)
	binary.BigEndian.PutUint16(udp[2:4], dstPort)
	binary.BigEndian.PutUint16(udp[4:6], uint16(udpLen))

	payload := make([]byte, payloadLen)

	var full []byte
	full = append(full, eth...)
	full = append(full, ip...)
	full = append(full, udp...)
	full = append(full, payload...)
	return full
}

func makeVLANIPv4TCP(srcIP, dstIP net.IP, srcPort, dstPort uint16) []byte {
	eth := make([]byte, 18)
	binary.BigEndian.PutUint16(eth[12:14], etherTypeVLAN)
	binary.BigEndian.PutUint16(eth[14:16], 100) // VLAN ID 100
	binary.BigEndian.PutUint16(eth[16:18], etherTypeIPv4)

	ip := make([]byte, 20)
	ip[0] = 0x45
	ip[9] = protoTCP
	copy(ip[12:16], srcIP.To4())
	copy(ip[16:20], dstIP.To4())

	tcp := make([]byte, 20)
	binary.BigEndian.PutUint16(tcp[0:2], srcPort)
	binary.BigEndian.PutUint16(tcp[2:4], dstPort)
	tcp[12] = 0x50

	var full []byte
	full = append(full, eth...)
	full = append(full, ip...)
	full = append(full, tcp...)
	return full
}

func makeLinuxSLLIPv4TCP(srcIP, dstIP net.IP, srcPort, dstPort uint16) []byte {
	sll := make([]byte, 16)
	binary.BigEndian.PutUint16(sll[14:16], etherTypeIPv4)

	ip := make([]byte, 20)
	ip[0] = 0x45
	ip[9] = protoTCP
	copy(ip[12:16], srcIP.To4())
	copy(ip[16:20], dstIP.To4())

	tcp := make([]byte, 20)
	binary.BigEndian.PutUint16(tcp[0:2], srcPort)
	binary.BigEndian.PutUint16(tcp[2:4], dstPort)
	tcp[12] = 0x50

	var full []byte
	full = append(full, sll...)
	full = append(full, ip...)
	full = append(full, tcp...)
	return full
}

func makeIPv6TCP(srcIP, dstIP net.IP, srcPort, dstPort uint16) []byte {
	eth := make([]byte, 14)
	binary.BigEndian.PutUint16(eth[12:14], etherTypeIPv6)

	ip6 := make([]byte, 40)
	ip6[0] = 0x60 // IPv6
	ip6[6] = protoTCP
	copy(ip6[8:24], srcIP.To16())
	copy(ip6[24:40], dstIP.To16())

	tcp := make([]byte, 20)
	binary.BigEndian.PutUint16(tcp[0:2], srcPort)
	binary.BigEndian.PutUint16(tcp[2:4], dstPort)
	tcp[12] = 0x50

	var full []byte
	full = append(full, eth...)
	full = append(full, ip6...)
	full = append(full, tcp...)
	return full
}

func TestPacketCollectorCollectsAndAggregates(t *testing.T) {
	localIP := net.ParseIP("192.168.1.50")
	remoteIP := net.ParseIP("93.184.216.34")

	t1 := time.Date(2026, 9, 21, 9, 10, 0, 0, time.UTC)
	t2 := time.Date(2026, 9, 21, 9, 12, 0, 0, time.UTC)

	// Two HTTPS packets between same endpoints
	pkt1 := makeEthernetIPv4TCP(localIP, remoteIP, 54321, 443, 100)
	pkt2 := makeEthernetIPv4TCP(localIP, remoteIP, 54322, 443, 200)

	// One DNS packet to a different destination
	dnsIP := net.ParseIP("1.1.1.1")
	pkt3 := makeEthernetIPv4UDP(localIP, dnsIP, 53200, 53, 40)

	pcapBytes := buildSyntheticPCAP(binary.LittleEndian, false, linkTypeEthernet, [][]byte{pkt1, pkt2, pkt3}, []time.Time{t1, t2, t1})

	mapper := NewDeviceMapper()
	mapper.MapIP("192.168.1.50", "laptop-a")

	collector := NewPacketCollectorFromReader(bytes.NewReader(pcapBytes), WithDeviceMapper(mapper))

	observations, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect failed: %v", err)
	}

	if len(observations) != 3 {
		t.Fatalf("expected 3 timestamp-preserving observations, got %d", len(observations))
	}

	// 1st: laptop-a -> 1.1.1.1 (dns)
	obs0 := observations[0]
	if obs0.DeviceID != "laptop-a" || obs0.Destination != "1.1.1.1" || obs0.Protocol != "dns" {
		t.Errorf("unexpected obs0: %+v", obs0)
	}
	if obs0.Connections != 1 {
		t.Errorf("expected 1 connection for dns, got %d", obs0.Connections)
	}

	// 2nd: laptop-a -> 93.184.216.34 (https)
	obs1 := observations[1]
	if obs1.DeviceID != "laptop-a" || obs1.Destination != "93.184.216.34" || obs1.Protocol != "https" {
		t.Errorf("unexpected obs1: %+v", obs1)
	}
	if obs1.Connections != 1 || observations[2].Connections != 1 || obs1.Bytes != int64(len(pkt1)) || observations[2].Bytes != int64(len(pkt2)) {
		t.Fatalf("lost packet totals: %+v", observations)
	}
	if !obs1.ObservedAt.Equal(t1) || !observations[2].ObservedAt.Equal(t2) {
		t.Fatalf("lost packet times: %+v", observations)
	}

}

func TestPacketCollectorBigEndianAndNanoSec(t *testing.T) {
	localIP := net.ParseIP("192.168.1.50")
	remoteIP := net.ParseIP("93.184.216.34")
	pkt := makeEthernetIPv4TCP(localIP, remoteIP, 1234, 80, 50)

	t1 := time.Date(2026, 9, 21, 10, 0, 0, 123456789, time.UTC)
	pcapBytes := buildSyntheticPCAP(binary.BigEndian, true, linkTypeEthernet, [][]byte{pkt}, []time.Time{t1})

	collector := NewPacketCollectorFromReader(bytes.NewReader(pcapBytes))
	observations, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect failed: %v", err)
	}

	if len(observations) != 1 {
		t.Fatalf("expected 1 observation, got %d", len(observations))
	}
	if observations[0].Protocol != "http" {
		t.Errorf("expected protocol http, got %s", observations[0].Protocol)
	}
}

func TestPacketCollectorVLANAndLinuxSLL(t *testing.T) {
	localIP := net.ParseIP("192.168.1.25")
	remoteIP := net.ParseIP("10.0.0.1")

	vlanPkt := makeVLANIPv4TCP(localIP, remoteIP, 5000, 554)
	pcapVLAN := buildSyntheticPCAP(binary.LittleEndian, false, linkTypeEthernet, [][]byte{vlanPkt}, nil)

	c1 := NewPacketCollectorFromReader(bytes.NewReader(pcapVLAN))
	obs1, err := c1.Collect(context.Background())
	if err != nil {
		t.Fatalf("VLAN collection failed: %v", err)
	}
	if len(obs1) != 1 || obs1[0].Protocol != "rtsp" {
		t.Errorf("expected rtsp observation from VLAN packet, got %+v", obs1)
	}

	sllPkt := makeLinuxSLLIPv4TCP(localIP, remoteIP, 5000, 631)
	pcapSLL := buildSyntheticPCAP(binary.LittleEndian, false, linkTypeLinuxSLL, [][]byte{sllPkt}, nil)

	c2 := NewPacketCollectorFromReader(bytes.NewReader(pcapSLL))
	obs2, err := c2.Collect(context.Background())
	if err != nil {
		t.Fatalf("Linux SLL collection failed: %v", err)
	}
	if len(obs2) != 1 || obs2[0].Protocol != "ipp" {
		t.Errorf("expected ipp observation from Linux SLL packet, got %+v", obs2)
	}
}

func TestPacketCollectorIPv6(t *testing.T) {
	localIP := net.ParseIP("fd00::1")
	remoteIP := net.ParseIP("2606:4700::6810:1")
	pkt := makeIPv6TCP(localIP, remoteIP, 4000, 443)

	pcapBytes := buildSyntheticPCAP(binary.LittleEndian, false, linkTypeEthernet, [][]byte{pkt}, nil)
	collector := NewPacketCollectorFromReader(bytes.NewReader(pcapBytes))

	obs, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatalf("IPv6 collection failed: %v", err)
	}
	if len(obs) != 1 || obs[0].Protocol != "https" {
		t.Errorf("expected 1 https observation for IPv6, got %+v", obs)
	}
}

func TestPacketCollectorInboundDirection(t *testing.T) {
	remoteIP := net.ParseIP("93.184.216.34")
	localIP := net.ParseIP("192.168.1.100")

	// Packet incoming: remote -> local
	pkt := makeEthernetIPv4TCP(remoteIP, localIP, 443, 50123, 200)
	pcapBytes := buildSyntheticPCAP(binary.LittleEndian, false, linkTypeEthernet, [][]byte{pkt}, nil)

	mapper := NewDeviceMapper()
	mapper.MapIP("192.168.1.100", "my-desktop")

	collector := NewPacketCollectorFromReader(bytes.NewReader(pcapBytes), WithDeviceMapper(mapper))
	obs, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect failed: %v", err)
	}

	if len(obs) != 1 {
		t.Fatalf("expected 1 observation, got %d", len(obs))
	}
	if obs[0].DeviceID != "my-desktop" {
		t.Errorf("expected device my-desktop, got %s", obs[0].DeviceID)
	}
	if obs[0].Destination != "93.184.216.34" {
		t.Errorf("expected destination 93.184.216.34, got %s", obs[0].Destination)
	}
}

func TestPacketCollectorContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	collector := NewPacketCollectorFromReader(bytes.NewReader([]byte{}))
	_, err := collector.Collect(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

func TestPacketCollectorRejectsEmptyAndCorrupt(t *testing.T) {
	// Empty reader
	cEmpty := NewPacketCollectorFromReader(bytes.NewReader(nil))
	_, err := cEmpty.Collect(context.Background())
	if !errors.Is(err, ErrNoObservations) {
		t.Errorf("expected ErrNoObservations on empty input, got %v", err)
	}

	// Empty capture with valid header but 0 packets
	emptyPCAP := buildSyntheticPCAP(binary.LittleEndian, false, linkTypeEthernet, nil, nil)
	cHeaderOnly := NewPacketCollectorFromReader(bytes.NewReader(emptyPCAP))
	_, err = cHeaderOnly.Collect(context.Background())
	if !errors.Is(err, ErrNoObservations) {
		t.Errorf("expected ErrNoObservations on header-only pcap, got %v", err)
	}

	// Truncated header (fewer than 24 bytes)
	cTruncated := NewPacketCollectorFromReader(bytes.NewReader([]byte{0xd4, 0xc3, 0xb2, 0xa1, 0x02, 0x00}))
	_, err = cTruncated.Collect(context.Background())
	if err == nil || !strings.Contains(err.Error(), "truncated pcap global header") {
		t.Errorf("expected truncated header error, got %v", err)
	}

	// Corrupt magic number (24 bytes of garbage)
	garbage := make([]byte, 24)
	garbage[0] = 0x12
	garbage[1] = 0x34
	cCorrupt := NewPacketCollectorFromReader(bytes.NewReader(garbage))
	_, err = cCorrupt.Collect(context.Background())
	if err == nil || !strings.Contains(err.Error(), "unsupported pcap magic bytes") {
		t.Errorf("expected unsupported pcap magic error, got %v", err)
	}

	// PCAPNG format
	pcapngHeader := make([]byte, 24)
	pcapngHeader[0] = 0x0a
	pcapngHeader[1] = 0x0d
	pcapngHeader[2] = 0x0d
	pcapngHeader[3] = 0x0a
	cPCAPNG := NewPacketCollectorFromReader(bytes.NewReader(pcapngHeader))
	_, err = cPCAPNG.Collect(context.Background())
	if err == nil || !strings.Contains(err.Error(), "pcapng format is not supported") {
		t.Errorf("expected pcapng rejection error, got %v", err)
	}

	// Nil reader provider
	cNil := NewPacketCollector(nil)
	_, err = cNil.Collect(context.Background())
	if err == nil {
		t.Errorf("expected error with nil reader provider")
	}
}

func TestPacketCollector_ExcludesExternalIPDevices(t *testing.T) {
	extIP1 := net.ParseIP("8.8.8.8")
	extIP2 := net.ParseIP("1.1.1.1")
	pkt := makeEthernetIPv4UDP(extIP1, extIP2, 53200, 53, 40)
	t1 := time.Date(2026, 9, 21, 10, 0, 0, 0, time.UTC)
	pcapBytes := buildSyntheticPCAP(binary.LittleEndian, false, linkTypeEthernet, [][]byte{pkt}, []time.Time{t1})

	collector := NewPacketCollectorFromReader(bytes.NewReader(pcapBytes))
	obs, err := collector.Collect(context.Background())
	if err != ErrNoObservations {
		t.Fatalf("expected ErrNoObservations when neither endpoint is local, got err=%v, obs=%v", err, obs)
	}
}
