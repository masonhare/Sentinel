package discovery

import (
	"net"
	"os"
	"project-sentinel/internal/netutil"
	"strings"
)

// LocalInterface describes a locally assigned interface's MAC and hostname.
type LocalInterface struct {
	MAC  string
	Name string
}

// LocalInterfaces reports addresses actually assigned to this computer, rather
// than addresses that merely occur in observed frames or the neighbor cache.
func LocalInterfaces() map[string]LocalInterface {
	result := map[string]LocalInterface{}
	hostname, _ := os.Hostname()
	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || len(iface.HardwareAddr) != 6 {
			continue
		}
		addresses, _ := iface.Addrs()
		for _, address := range addresses {
			raw := netutil.IP(strings.Split(address.String(), "/")[0])
			ip := net.ParseIP(raw)
			if ip == nil || ip.IsUnspecified() || ip.IsLoopback() {
				continue
			}
			result[ip.String()] = LocalInterface{MAC: iface.HardwareAddr.String(), Name: hostname}
		}
	}
	return result
}
