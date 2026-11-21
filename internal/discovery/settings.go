package discovery

import (
	"fmt"
	"net"
	"os"
	"strings"
)

// Settings controls network I/O only; behavioral detection is independent.
type Settings struct {
	CIDR           string `json:"cidr"`
	SweepMinutes   int    `json:"sweepMinutes"`
	RecheckMinutes int    `json:"recheckMinutes"`
	PassiveOnly    bool   `json:"passiveOnly"`
}

func DefaultSettings() Settings {
	return Settings{CIDR: strings.TrimSpace(os.Getenv("SENTINEL_DISCOVERY_CIDR")), SweepMinutes: 10, RecheckMinutes: 5}
}
func (s Settings) Validate(networks []*net.IPNet) error {
	if s.SweepMinutes != 1 && s.SweepMinutes != 5 && s.SweepMinutes != 10 && s.SweepMinutes != 30 && s.SweepMinutes != 60 {
		return fmt.Errorf("choose a discovery interval of 1, 5, 10, 30 or 60 minutes")
	}
	if s.RecheckMinutes != 1 && s.RecheckMinutes != 5 && s.RecheckMinutes != 15 && s.RecheckMinutes != 30 {
		return fmt.Errorf("choose a device recheck interval of 1, 5, 15 or 30 minutes")
	}
	if s.CIDR == "" {
		return nil
	}
	ip, n, err := net.ParseCIDR(s.CIDR)
	if err != nil || ip.To4() == nil || !ip.IsPrivate() {
		return fmt.Errorf("enter a private IPv4 subnet, such as 192.168.1.0/24")
	}
	ones, bits := n.Mask.Size()
	if bits != 32 || ones < 20 || ones > 30 {
		return fmt.Errorf("discovery subnets must be between /20 and /30")
	}
	for _, local := range networks {
		if local.Contains(n.IP) && local.Contains(lastAddress(n)) {
			return nil
		}
	}
	return fmt.Errorf("choose a subnet within this collector's connected local network")
}
