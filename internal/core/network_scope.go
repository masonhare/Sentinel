package core

import "net"

// HostOnLAN uses configured interface prefixes, not the assumption that every
// private address is on this LAN. A globally routable IPv6 host can still be
// on-link; unrelated Internet peers cannot become device identities.
func HostOnLAN(address string, networks []*net.IPNet) bool {
	ip := net.ParseIP(address)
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
