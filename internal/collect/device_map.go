package collect

import (
	"net"
	"project-sentinel/internal/core"
	"strings"
)

// DeviceMapper identifies and names monitored devices from network identifiers
// (IP addresses or MAC addresses) and distinguishes local from remote traffic.
type DeviceMapper struct {
	namesByIP  map[string]string
	namesByMAC map[string]string
	subnets    []*net.IPNet
	strictLAN  bool
}

// NewDeviceMapper creates a device mapper with optional static mappings and subnets.
func NewDeviceMapper() *DeviceMapper {
	return &DeviceMapper{
		namesByIP:  make(map[string]string),
		namesByMAC: make(map[string]string),
		subnets:    make([]*net.IPNet, 0),
	}
}

// NewLANDeviceMapper is fail-closed when no active interface prefixes exist.
func NewLANDeviceMapper(networks []*net.IPNet) *DeviceMapper {
	m := NewDeviceMapper()
	m.strictLAN = true
	m.subnets = networks
	return m
}

// AddLocalSubnet registers a CIDR range as local network space (e.g. "192.168.1.0/24").
func (m *DeviceMapper) AddLocalSubnet(cidr string) error {
	_, ipNet, err := net.ParseCIDR(strings.TrimSpace(cidr))
	if err != nil {
		return err
	}
	m.subnets = append(m.subnets, ipNet)
	return nil
}

// MapIP assigns a friendly device identifier to an IP address.
func (m *DeviceMapper) MapIP(ip string, deviceID string) {
	cleanIP := strings.TrimSpace(ip)
	cleanID := strings.TrimSpace(deviceID)
	if cleanIP != "" && cleanID != "" {
		m.namesByIP[cleanIP] = cleanID
	}
}

// MapMAC assigns a friendly device identifier to a MAC address.
func (m *DeviceMapper) MapMAC(mac string, deviceID string) {
	cleanMAC := strings.ToLower(strings.TrimSpace(mac))
	cleanID := strings.TrimSpace(deviceID)
	if cleanMAC != "" && cleanID != "" {
		m.namesByMAC[cleanMAC] = cleanID
	}
}

// ResolveDevice returns the device identifier for an IP and MAC, falling back
// to the IP address string if no explicit mapping exists.
func (m *DeviceMapper) ResolveDevice(ip string, mac string) string {
	cleanMAC := strings.ToLower(strings.TrimSpace(mac))
	if cleanMAC != "" {
		if id, ok := m.namesByMAC[cleanMAC]; ok && id != "" {
			return id
		}
	}

	cleanIP := strings.TrimSpace(ip)
	if cleanIP != "" {
		if id, ok := m.namesByIP[cleanIP]; ok && id != "" {
			return id
		}
		return cleanIP
	}

	if cleanMAC != "" {
		return cleanMAC
	}
	return "unknown-device"
}

// IsLocal reports whether an IP address belongs to any registered local subnet.
// If no subnets have been configured, standard private IP blocks (RFC 1918 & RFC 4193)
// and loopback addresses are treated as local by default.
func (m *DeviceMapper) IsLocal(ipStr string) bool {
	if m.strictLAN {
		return core.HostOnLAN(strings.TrimSpace(ipStr), m.subnets)
	}
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil {
		return false
	}

	if len(m.subnets) > 0 {
		for _, subnet := range m.subnets {
			if subnet.Contains(ip) {
				return true
			}
		}
		return false
	}

	// Default fallback: private or loopback ranges
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
}
