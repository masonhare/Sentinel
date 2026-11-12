//go:build !linux

package collect

import "net"

func enableSocketLoss(*net.UDPConn) bool                           { return false }
func (r *socketLossReader) read(buf []byte) (int, net.Addr, error) { return r.conn.ReadFrom(buf) }
