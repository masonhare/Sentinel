package collect

import (
	"bytes"
	"encoding/binary"
	"net"
	"time"
)

type netFlowV5TestRecord struct {
	srcIP   net.IP
	dstIP   net.IP
	packets uint32
	octets  uint32
	srcPort uint16
	dstPort uint16
	proto   uint8
}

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

func buildNetFlowV5Packet(records []netFlowV5TestRecord) []byte {
	var buf bytes.Buffer
	// Header: 24 bytes
	_ = binary.Write(&buf, binary.BigEndian, uint16(5))            // Version = 5
	_ = binary.Write(&buf, binary.BigEndian, uint16(len(records))) // Count
	_ = binary.Write(&buf, binary.BigEndian, uint32(100000))       // SysUptime
	_ = binary.Write(&buf, binary.BigEndian, uint32(1790000000))   // UnixSecs
	_ = binary.Write(&buf, binary.BigEndian, uint32(0))            // UnixNsecs
	_ = binary.Write(&buf, binary.BigEndian, uint32(1))            // FlowSequence
	_ = binary.Write(&buf, binary.BigEndian, uint8(0))             // EngineType
	_ = binary.Write(&buf, binary.BigEndian, uint8(0))             // EngineID
	_ = binary.Write(&buf, binary.BigEndian, uint16(0))            // SamplingInterval

	for _, r := range records {
		rec := make([]byte, 48)
		copy(rec[0:4], r.srcIP.To4())
		copy(rec[4:8], r.dstIP.To4())
		binary.BigEndian.PutUint32(rec[16:20], r.packets)
		binary.BigEndian.PutUint32(rec[20:24], r.octets)
		binary.BigEndian.PutUint16(rec[32:34], r.srcPort)
		binary.BigEndian.PutUint16(rec[34:36], r.dstPort)
		rec[38] = r.proto
		buf.Write(rec)
	}
	return buf.Bytes()
}
