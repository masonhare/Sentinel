//go:build !windows

package discovery

// The native ICMP sweep populates the OS neighbor table on other platforms.
func probeARP(address string) string { return "" }
