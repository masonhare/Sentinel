package core

import (
	"net"
	"testing"
)

func TestLANScopeUsesActualPrefixes(t *testing.T) {
	_, v4, _ := net.ParseCIDR("192.168.4.0/22")
	_, v6, _ := net.ParseCIDR("2001:db8:1234::/64")
	_, link, _ := net.ParseCIDR("fe80::/64")
	networks := []*net.IPNet{v4, v6, link}
	for ip, want := range map[string]bool{"192.168.4.20": true, "192.168.4.255": true, "192.168.5.0": true, "192.168.7.255": false, "192.168.4.0": false, "10.0.0.5": false, "8.8.8.8": false, "0.0.0.0": false, "::": false, "224.0.0.251": false, "ff02::fb": false, "127.0.0.1": false, "2001:db8:1234::5": true, "2001:db8:9999::5": false, "fe80::5": true} {
		if got := HostOnLAN(ip, networks); got != want {
			t.Errorf("%s: %v want %v", ip, got, want)
		}
	}
	if HostOnLAN("192.168.4.20", nil) {
		t.Fatal("empty scope must fail closed")
	}
}
