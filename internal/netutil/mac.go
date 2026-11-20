package netutil

import (
	"net"
	"strings"
)

// MAC formats a six-byte Ethernet address; multicast values remain valid frames.
func MAC(raw []byte) string {
	if len(raw) != 6 {
		return ""
	}
	return net.HardwareAddr(raw).String()
}

// UnicastMAC canonicalizes a nonzero six-byte device address, or returns empty.
func UnicastMAC(raw string) string {
	value, err := net.ParseMAC(strings.TrimSpace(raw))
	if err != nil || len(value) != 6 || value[0]&1 != 0 {
		return ""
	}
	canonical := MAC(value)
	if canonical == "00:00:00:00:00:00" {
		return ""
	}
	return canonical
}
