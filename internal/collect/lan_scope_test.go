package collect

import (
	"net"
	"testing"
	"time"
)

func TestLANAttributionRetainsPublicPeersButNeverTheirDeviceIdentity(t *testing.T) {
	_, prefix, _ := net.ParseCIDR("192.168.4.0/22")
	c := NewPacketCollector(nil, WithDeviceMapper(NewLANDeviceMapper([]*net.IPNet{prefix})))
	for _, tc := range []struct{ src, dst, device, peer string }{
		{"192.168.4.20", "8.8.8.8", "192.168.4.20", "8.8.8.8"},
		{"8.8.8.8", "192.168.4.20", "192.168.4.20", "8.8.8.8"},
		{"8.8.8.8", "1.1.1.1", "", ""}, {"10.0.0.5", "1.1.1.1", "", ""},
		{"0.0.0.0", "255.255.255.255", "", ""}, {"192.168.4.20", "192.168.4.25", "192.168.4.20", "192.168.4.25"},
	} {
		device, peer := c.attributeEndpoints(tc.src, tc.dst, "", "")
		if device != tc.device || peer != tc.peer {
			t.Fatalf("%s -> %s became %s -> %s", tc.src, tc.dst, device, peer)
		}
	}
	p := c.packetContext(linkTypeEthernet, nil, "10.0.0.5", "192.168.4.20", "02:03:04:05:06:07", "02:03:04:05:06:08", time.Now())
	if p.SourceIP != "" || len(p.Identities) != 1 || p.Identities[0].IP != "192.168.4.20" {
		t.Fatalf("off-LAN metadata leaked: %+v", p)
	}
	if NewLANDeviceMapper(nil).IsLocal("192.168.4.20") {
		t.Fatal("missing active interface must not enable all private networks")
	}
	generic := NewPacketCollector(nil)
	if id, _ := generic.attributeEndpoints("8.8.8.8", "1.1.1.1", "", ""); id != "" {
		t.Fatal("unconfigured public source became a device")
	}
}
