//go:build linux

package collect

import (
	"encoding/binary"
	"golang.org/x/sys/unix"
	"net"
)

func enableSocketLoss(conn *net.UDPConn) bool {
	raw, err := conn.SyscallConn()
	if err != nil {
		return false
	}
	var setErr error
	err = raw.Control(func(fd uintptr) { setErr = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_RXQ_OVFL, 1) })
	return err == nil && setErr == nil
}
func (r *socketLossReader) read(buf []byte) (int, net.Addr, error) {
	if !r.enabled {
		return r.conn.ReadFrom(buf)
	}
	ancillary := make([]byte, unix.CmsgSpace(4))
	n, oobn, _, from, err := r.udp.ReadMsgUDP(buf, ancillary)
	if err == nil {
		messages, e := unix.ParseSocketControlMessage(ancillary[:oobn])
		if e == nil {
			for _, m := range messages {
				if m.Header.Level == unix.SOL_SOCKET && m.Header.Type == unix.SO_RXQ_OVFL && len(m.Data) >= 4 {
					r.record(binary.NativeEndian.Uint32(m.Data))
				}
			}
		}
	}
	return n, from, err
}
