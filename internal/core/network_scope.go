package core

import (
	"net"
	"project-sentinel/internal/netutil"
)

// HostOnLAN uses configured interface prefixes, not the assumption that every
// private address is on this LAN. A globally routable IPv6 host can still be
// on-link; unrelated Internet peers cannot become device identities.
func HostOnLAN(address string, networks []*net.IPNet) bool {
	return netutil.HostOnLAN(address, networks)
}
