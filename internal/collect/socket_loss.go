package collect

import (
	"net"
	"sync/atomic"
)

type socketLossReader struct {
	conn    net.PacketConn
	udp     *net.UDPConn
	enabled bool
	dropped atomic.Uint64
	last    uint32
}

func newSocketLossReader(conn net.PacketConn) *socketLossReader {
	r := &socketLossReader{conn: conn}
	if udp, ok := conn.(*net.UDPConn); ok {
		r.udp = udp
		r.enabled = enableSocketLoss(udp)
	}
	return r
}
func (r *socketLossReader) record(n uint32) { r.dropped.Add(uint64(n - r.last)); r.last = n }
