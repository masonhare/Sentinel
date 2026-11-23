package collect

import (
	"encoding/binary"
	"net"
	"testing"
)

func TestPCAPDecoder_ValidEthernetIPv4TCP(t *testing.T) {
	d := NewPCAPDecoder()

	// Build a valid Ethernet + IPv4 + TCP packet
	// Ethernet: dst MAC (6), src MAC (6), EtherType IPv4 (2) = 14 bytes
	eth := []byte{
		0x00, 0x11, 0x22, 0x33, 0x44, 0x55, // dst MAC
		0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, // src MAC
		0x08, 0x00, // IPv4
	}
	// IPv4: 20 bytes
	ip := make([]byte, 20)
	ip[0] = 0x45                                       // Version 4, IHL 5 (20 bytes)
	binary.BigEndian.PutUint16(ip[2:4], 40)            // Total length 40
	ip[9] = 6                                          // TCP
	copy(ip[12:16], net.ParseIP("192.168.1.10").To4()) // Src IP
	copy(ip[16:20], net.ParseIP("1.1.1.1").To4())      // Dst IP

	// TCP: 20 bytes
	tcp := make([]byte, 20)
	binary.BigEndian.PutUint16(tcp[0:2], 49152) // Src port
	binary.BigEndian.PutUint16(tcp[2:4], 443)   // Dst port (https)
	tcp[12] = 0x50                              // Data offset 5 (20 bytes)

	pktBytes := append(eth, append(ip, tcp...)...)
	decoded, err := d.DecodePayload(LinkTypeEthernet, pktBytes, int64(len(pktBytes)))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !decoded.Valid {
		t.Fatalf("expected valid decoded packet")
	}
	if decoded.SrcIP != "192.168.1.10" || decoded.DstIP != "1.1.1.1" {
		t.Errorf("unexpected IPs: src=%s dst=%s", decoded.SrcIP, decoded.DstIP)
	}
	if decoded.SrcMAC != "aa:bb:cc:dd:ee:ff" || decoded.DstMAC != "00:11:22:33:44:55" {
		t.Errorf("unexpected MACs: src=%s dst=%s", decoded.SrcMAC, decoded.DstMAC)
	}
	if decoded.Protocol != "https" {
		t.Errorf("expected protocol https, got %s", decoded.Protocol)
	}
	if d.MalformedPackets() != 0 {
		t.Errorf("expected 0 malformed packets, got %d", d.MalformedPackets())
	}
}

func TestPCAPDecoder_ValidLinuxSLL2(t *testing.T) {
	d := NewPCAPDecoder()

	// Linux Cooked Capture v2 (LINKTYPE_LINUX_SLL2 = 276): 20 bytes
	sll2 := make([]byte, 20)
	binary.BigEndian.PutUint16(sll2[0:2], 0x0800) // Protocol IPv4
	sll2[11] = 6                                  // llAddrLen = 6
	copy(sll2[12:18], []byte{0x10, 0x20, 0x30, 0x40, 0x50, 0x60})

	// IPv4: 20 bytes
	ip := make([]byte, 20)
	ip[0] = 0x45
	binary.BigEndian.PutUint16(ip[2:4], 28)
	ip[9] = 17                                     // UDP
	copy(ip[12:16], net.ParseIP("10.0.0.5").To4()) // Src IP
	copy(ip[16:20], net.ParseIP("8.8.8.8").To4())  // Dst IP

	// UDP: 8 bytes
	udp := make([]byte, 8)
	binary.BigEndian.PutUint16(udp[0:2], 5353) // Src port
	binary.BigEndian.PutUint16(udp[2:4], 53)   // Dst port (dns)
	binary.BigEndian.PutUint16(udp[4:6], 8)    // Length 8

	pktBytes := append(sll2, append(ip, udp...)...)
	decoded, err := d.DecodePayload(LinkTypeLinuxSLL2, pktBytes, int64(len(pktBytes)))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !decoded.Valid {
		t.Fatalf("expected valid decoded packet")
	}
	if decoded.SrcIP != "10.0.0.5" || decoded.DstIP != "8.8.8.8" {
		t.Errorf("unexpected IPs: src=%s dst=%s", decoded.SrcIP, decoded.DstIP)
	}
	if decoded.SrcMAC != "10:20:30:40:50:60" {
		t.Errorf("expected MAC 10:20:30:40:50:60, got %s", decoded.SrcMAC)
	}
	if decoded.Protocol != "dns" {
		t.Errorf("expected protocol dns, got %s", decoded.Protocol)
	}
	if d.MalformedPackets() != 0 {
		t.Errorf("expected 0 malformed packets, got %d", d.MalformedPackets())
	}
}

func TestPCAPDecoder_TruncatedFrames(t *testing.T) {
	d := NewPCAPDecoder()

	truncatedCases := []struct {
		name     string
		linkType uint32
		data     []byte
	}{
		{"Ethernet < 14 bytes", LinkTypeEthernet, []byte{0x00, 0x11, 0x22}},
		{"VLAN tagged < 18 bytes", LinkTypeEthernet, []byte{
			0x00, 0x11, 0x22, 0x33, 0x44, 0x55,
			0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb,
			0x81, 0x00, 0x00, // truncated VLAN tag
		}},
		{"Linux SLL < 16 bytes", LinkTypeLinuxSLL, []byte{0x00, 0x01, 0x02}},
		{"Linux SLL2 < 20 bytes", LinkTypeLinuxSLL2, make([]byte, 15)},
		{"Loopback < 4 bytes", LinkTypeLoopback, []byte{0x02}},
		{"Raw IP empty", LinkTypeRaw, []byte{}},
		{"IPv4 < 20 bytes", LinkTypeRawIPv4, []byte{0x45, 0x00, 0x00}},
	}

	for _, tc := range truncatedCases {
		t.Run(tc.name, func(t *testing.T) {
			before := d.MalformedPackets()
			_, err := d.DecodePayload(tc.linkType, tc.data, int64(len(tc.data)))
			if err == nil {
				t.Errorf("expected error for truncated data, got nil")
			}
			after := d.MalformedPackets()
			if after != before+1 {
				t.Errorf("expected malformed counter to increment from %d to %d, got %d", before, before+1, after)
			}
		})
	}
}

func TestPCAPDecoder_MalformedIPv4Headers(t *testing.T) {
	d := NewPCAPDecoder()

	tests := []struct {
		name string
		data []byte
	}{
		{
			name: "Version not 4",
			data: func() []byte {
				b := make([]byte, 20)
				b[0] = 0x55 // Version 5
				return b
			}(),
		},
		{
			name: "IHL < 5 (less than 20 bytes)",
			data: func() []byte {
				b := make([]byte, 20)
				b[0] = 0x44 // Version 4, IHL 4 (16 bytes)
				return b
			}(),
		},
		{
			name: "Total length < IHL",
			data: func() []byte {
				b := make([]byte, 20)
				b[0] = 0x45
				binary.BigEndian.PutUint16(b[2:4], 15) // Total length 15 < 20
				return b
			}(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before := d.MalformedPackets()
			_, err := d.DecodePayload(LinkTypeRawIPv4, tc.data, int64(len(tc.data)))
			if err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
			if d.MalformedPackets() != before+1 {
				t.Errorf("expected malformed counter to increment")
			}
		})
	}
}

func TestPCAPDecoder_MalformedTCPAndUDP(t *testing.T) {
	d := NewPCAPDecoder()

	// Base IPv4 header (20 bytes)
	baseIP := make([]byte, 20)
	baseIP[0] = 0x45
	binary.BigEndian.PutUint16(baseIP[2:4], 60)
	copy(baseIP[12:16], net.ParseIP("192.168.1.1").To4())
	copy(baseIP[16:20], net.ParseIP("192.168.1.2").To4())

	t.Run("TCP data offset < 20", func(t *testing.T) {
		ip := append([]byte(nil), baseIP...)
		ip[9] = 6 // TCP
		tcp := make([]byte, 20)
		tcp[12] = 0x40 // Data offset 4 (16 bytes < 20)
		data := append(ip, tcp...)

		before := d.MalformedPackets()
		_, err := d.DecodePayload(LinkTypeRawIPv4, data, int64(len(data)))
		if err == nil {
			t.Errorf("expected error for bad TCP data offset")
		}
		if d.MalformedPackets() != before+1 {
			t.Errorf("expected malformed increment")
		}
	})

	t.Run("TCP option with optLen < 2 causes loop prevention", func(t *testing.T) {
		ip := append([]byte(nil), baseIP...)
		ip[9] = 6 // TCP
		tcp := make([]byte, 24)
		tcp[12] = 0x60 // Data offset 6 (24 bytes -> 4 bytes options)
		// Option kind 2 (MSS), length 0 (invalid!)
		tcp[20] = 2
		tcp[21] = 0
		data := append(ip, tcp...)

		before := d.MalformedPackets()
		_, err := d.DecodePayload(LinkTypeRawIPv4, data, int64(len(data)))
		if err == nil {
			t.Errorf("expected error for corrupt TCP option length")
		}
		if d.MalformedPackets() != before+1 {
			t.Errorf("expected malformed increment")
		}
	})

	t.Run("TCP option with optLen exceeding buffer", func(t *testing.T) {
		ip := append([]byte(nil), baseIP...)
		ip[9] = 6 // TCP
		tcp := make([]byte, 24)
		tcp[12] = 0x60 // Data offset 6 (24 bytes)
		// Option kind 2, length 10 (exceeds 4 bytes of options)
		tcp[20] = 2
		tcp[21] = 10
		data := append(ip, tcp...)

		before := d.MalformedPackets()
		_, err := d.DecodePayload(LinkTypeRawIPv4, data, int64(len(data)))
		if err == nil {
			t.Errorf("expected error for out of bounds TCP option")
		}
		if d.MalformedPackets() != before+1 {
			t.Errorf("expected malformed increment")
		}
	})

	t.Run("UDP length < 8", func(t *testing.T) {
		ip := append([]byte(nil), baseIP...)
		ip[9] = 17 // UDP
		udp := make([]byte, 8)
		binary.BigEndian.PutUint16(udp[4:6], 4) // Length 4 < 8
		data := append(ip, udp...)

		before := d.MalformedPackets()
		_, err := d.DecodePayload(LinkTypeRawIPv4, data, int64(len(data)))
		if err == nil {
			t.Errorf("expected error for bad UDP length")
		}
		if d.MalformedPackets() != before+1 {
			t.Errorf("expected malformed increment")
		}
	})
}

func TestPCAPDecoder_UnsupportedLinkType(t *testing.T) {
	d := NewPCAPDecoder()
	before := d.MalformedPackets()
	_, err := d.DecodePayload(99999, []byte{0x01, 0x02, 0x03}, 3)
	if err == nil {
		t.Fatalf("expected error for unsupported link type")
	}
	if d.MalformedPackets() != before+1 {
		t.Errorf("expected malformed counter to increment")
	}

	d.ResetMalformed()
	if d.MalformedPackets() != 0 {
		t.Errorf("expected 0 after reset, got %d", d.MalformedPackets())
	}
}
