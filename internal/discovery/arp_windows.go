package discovery

import (
	"encoding/binary"
	"net"
	"syscall"
	"unsafe"
)

var sendARP = syscall.NewLazyDLL("iphlpapi.dll").NewProc("SendARP")

func probeARP(address string) string {
	ip := net.ParseIP(address).To4()
	if ip == nil {
		return ""
	}
	var hardware [8]byte
	size := uint32(6)
	result, _, _ := sendARP.Call(uintptr(binary.LittleEndian.Uint32(ip)), 0, uintptr(unsafe.Pointer(&hardware[0])), uintptr(unsafe.Pointer(&size)))
	if result != 0 || size != 6 {
		return ""
	}
	mac := net.HardwareAddr(hardware[:6])
	if mac[0]&1 != 0 || mac.String() == "00:00:00:00:00:00" {
		return ""
	}
	return mac.String()
}
