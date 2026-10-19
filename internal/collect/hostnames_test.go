package collect

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestAdvertisedHostnameRequiresSenderAddress(t *testing.T) {
	body := make([]byte, 12)
	body[2] = 0x84
	binary.BigEndian.PutUint16(body[6:8], 1)
	body = append(body, 5, 'p', 'h', 'o', 'n', 'e', 5, 'l', 'o', 'c', 'a', 'l', 0)
	body = append(body, 0, 1, 0x80, 1, 0, 0, 0, 120, 0, 4, 192, 168, 1, 55)
	c := NewPacketCollector(nil)
	packet := contextUDP("192.168.1.55", "224.0.0.251", 5353, 5353, body)
	p := c.packetContext(linkTypeEthernet, packet, "192.168.1.55", "224.0.0.251", "", "", time.Now())
	if len(p.Hostnames) != 1 || p.Hostnames[0].Name != "phone.local" {
		t.Fatalf("hostname: %+v", p)
	}
	if len(advertisedHostnames(body, "192.168.1.56")) != 0 {
		t.Fatal("other device address accepted")
	}
	for i := range body {
		advertisedHostnames(body[:i], "192.168.1.55")
	}
	body[2] = 0
	if len(advertisedHostnames(body, "192.168.1.55")) != 0 {
		t.Fatal("query accepted as hostname")
	}
}

func TestDHCPHostnameFromAssignedClient(t *testing.T) {
	body := make([]byte, 240)
	body[0], body[1], body[2] = 2, 1, 6
	copy(body[16:20], []byte{192, 168, 1, 55})
	copy(body[28:34], []byte{2, 3, 4, 5, 6, 7})
	binary.BigEndian.PutUint32(body[236:240], 0x63825363)
	body = append(body, 12, 5, 'P', 'h', 'o', 'n', 'e', 255)
	packet := contextUDP("192.168.1.1", "255.255.255.255", 67, 68, body)
	p := NewPacketCollector(nil).packetContext(linkTypeEthernet, packet, "192.168.1.1", "255.255.255.255", "", "", time.Now())
	if len(p.Hostnames) != 1 || p.Hostnames[0].IP != "192.168.1.55" || p.Hostnames[0].Name != "phone" {
		t.Fatalf("hostname: %+v", p.Hostnames)
	}
	if dhcpHostname([]byte{12, 20, 'a'}) != "" || dhcpHostname([]byte{12, 1, '<'}) != "" {
		t.Fatal("invalid options accepted")
	}
}
