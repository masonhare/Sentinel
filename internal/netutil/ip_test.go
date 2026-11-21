package netutil

import (
	"net"
	"testing"
)

func TestIPAndLANBoundaries(t *testing.T) {
	for raw, want := range map[string]string{" 192.168.4.30 ": "192.168.4.30", "fe80::1%eth0": "fe80::1", "::ffff:192.168.4.30": "192.168.4.30", "invalid": ""} {
		if got := IP(raw); got != want {
			t.Fatalf("IP(%q)=%q, want %q", raw, got, want)
		}
	}
	_, subnet, _ := net.ParseCIDR("192.168.4.0/24")
	for raw, want := range map[string]bool{"192.168.4.30": true, "192.168.4.0": false, "192.168.4.255": false, "192.168.5.30": false, "127.0.0.1": false, "224.0.0.1": false, "0.0.0.0": false} {
		if got := HostOnLAN(raw, []*net.IPNet{nil, subnet}); got != want {
			t.Fatalf("host %s=%v, want %v", raw, got, want)
		}
	}
	_, pointToPoint, _ := net.ParseCIDR("192.168.4.0/31")
	if !HostOnLAN("192.168.4.0", []*net.IPNet{pointToPoint}) {
		t.Fatal("/31 endpoint rejected")
	}
	_, globalV6, _ := net.ParseCIDR("2001:db8::/64")
	if !HostOnLAN("2001:db8::1", []*net.IPNet{globalV6}) {
		t.Fatal("on-link IPv6 rejected")
	}
}
