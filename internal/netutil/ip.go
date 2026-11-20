// Package netutil provides shared network identifier validation and formatting.
package netutil

import (
	"net"
	"strings"
)

// IP returns the canonical address, removing an interface zone, or an empty string.
func IP(raw string) string {
	ip := net.ParseIP(strings.Split(strings.TrimSpace(raw), "%")[0])
	if ip == nil {
		return ""
	}
	return ip.String()
}

// HostOnLAN checks actual interface prefixes and excludes non-host IPv4 addresses.
// Private address space alone does not establish membership of this LAN.
func HostOnLAN(address string, networks []*net.IPNet) bool {
	ip := net.ParseIP(IP(address))
	if ip == nil || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLoopback() {
		return false
	}
	for _, n := range networks {
		if n == nil || !n.Contains(ip) {
			continue
		}
		ones, _ := n.Mask.Size()
		if v4 := ip.To4(); v4 != nil && len(n.Mask) == 4 && ones < 31 {
			network, broadcast := true, true
			for i := 0; i < 4; i++ {
				network = network && (v4[i]&^n.Mask[i] == 0)
				broadcast = broadcast && (v4[i]|n.Mask[i] == 255)
			}
			if network || broadcast {
				continue
			}
		}
		return true
	}
	return false
}
