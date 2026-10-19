package collect

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func dnsMessage(response bool, id uint16) []byte {
	data := make([]byte, 12)
	binary.BigEndian.PutUint16(data[:2], id)
	binary.BigEndian.PutUint16(data[4:6], 1)
	if response {
		data[2] = 0x81
		data[3] = 0x80
		binary.BigEndian.PutUint16(data[6:8], 1)
	}
	data = append(data, 7)
	data = append(data, []byte("updates")...)
	data = append(data, 7)
	data = append(data, []byte("example")...)
	data = append(data, 0, 0, 1, 0, 1)
	if response {
		data = append(data, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 1, 2, 3, 4)
	}
	return data
}
func contextUDP(src, dst string, sport, dport uint16, payload []byte) []byte {
	packet := makeEthernetIPv4UDP(net.ParseIP(src), net.ParseIP(dst), sport, dport, len(payload))
	copy(packet[42:], payload)
	return packet
}
func TestDNSContextRequiresMatchingQueryAndResponse(t *testing.T) {
	c := NewPacketCollector(nil)
	at := time.Now().UTC()
	client, server := "192.168.1.50", "8.8.8.8"
	response := contextUDP(server, client, 53, 50000, dnsMessage(true, 42))
	p := c.packetContext(linkTypeEthernet, response, server, client, "", "", at)
	if len(p.DNS) != 0 {
		t.Fatal("unsolicited DNS response trusted")
	}
	query := contextUDP(client, server, 50000, 53, dnsMessage(false, 42))
	c.packetContext(linkTypeEthernet, query, client, server, "", "", at)
	wrongPort := contextUDP(server, client, 53, 50001, dnsMessage(true, 42))
	p = c.packetContext(linkTypeEthernet, wrongPort, server, client, "", "", at)
	if len(p.DNS) != 0 {
		t.Fatal("unmatched client port trusted")
	}
	p = c.packetContext(linkTypeEthernet, response, server, client, "", "", at.Add(time.Second))
	if len(p.DNS) != 1 || p.DNS[0].Name != "updates.example" || p.DNS[0].Address != "1.2.3.4" || p.DNS[0].TTL != time.Minute {
		t.Fatalf("wrong DNS association: %+v", p)
	}
	if _, _, ok := dnsName([]byte{0xc0, 0}, 0); ok {
		t.Fatal("cyclic compressed name accepted")
	}
	c.packetContext(linkTypeEthernet, query, client, server, "", "", at)
	p = c.packetContext(linkTypeEthernet, response, server, client, "", "", at.Add(time.Minute))
	if len(p.DNS) != 0 {
		t.Fatal("expired pending DNS query trusted")
	}
}
func TestDHCPContextUsesClientHardwareAndAssignedAddress(t *testing.T) {
	body := make([]byte, 240)
	body[0], body[1], body[2] = 2, 1, 6
	copy(body[16:20], []byte{192, 168, 1, 55})
	copy(body[28:34], []byte{2, 3, 4, 5, 6, 7})
	binary.BigEndian.PutUint32(body[236:240], 0x63825363)
	packet := contextUDP("192.168.1.1", "255.255.255.255", 67, 68, body)
	p := NewPacketCollector(nil).packetContext(linkTypeEthernet, packet, "192.168.1.1", "255.255.255.255", "", "", time.Now())
	if len(p.Identities) != 1 || p.Identities[0].IP != "192.168.1.55" || p.Identities[0].MAC != "02:03:04:05:06:07" {
		t.Fatalf("DHCP identity: %+v", p)
	}
}
func TestLiveAggregationPreservesMeasurementBoundaries(t *testing.T) {
	b := NewStreamingBuffer(10)
	b.bucketWidth = time.Second
	at := time.Date(2026, 10, 19, 0, 0, 9, 900000000, time.UTC)
	for _, ts := range []time.Time{at, at.Add(200 * time.Millisecond)} {
		if !b.Add(core.Observation{DeviceID: "a", Destination: "b", Protocol: "https", Bytes: 10, Connections: 1, ObservedAt: ts}) {
			t.Fatal("buffer rejected observation")
		}
	}
	items := b.Drain()
	if len(items) != 2 || items[0].Bytes != 10 || items[1].Bytes != 10 {
		t.Fatalf("packets crossed a time boundary during aggregation: %+v", items)
	}
}
func TestStreamingPersistenceFailureReachesCaller(t *testing.T) {
	pkt := makeEthernetIPv4TCP(net.ParseIP("192.168.1.50"), net.ParseIP("8.8.8.8"), 50000, 443, 10)
	data := buildSyntheticPCAP(binary.LittleEndian, false, linkTypeEthernet, [][]byte{pkt}, nil)
	failure := errors.New("disk write failed")
	err := NewPacketCollector(nil).streamInternal(context.Background(), bytes.NewReader(data), time.Second, false, 10, func(context.Context, []core.Observation) error { return failure })
	if !errors.Is(err, failure) {
		t.Fatalf("persistence error disappeared: %v", err)
	}
}
