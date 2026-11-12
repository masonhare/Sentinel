//go:build linux

package collect

import (
	"net"
	"testing"
)

func TestLinuxSocketLossEnabledOnUDP(t *testing.T) {
	c, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := newSocketLossReader(c)
	if !r.enabled {
		t.Fatal("SO_RXQ_OVFL unavailable on local UDP socket")
	}
	if r.dropped.Load() != 0 {
		t.Fatal("invented socket loss")
	}
}
