package collect

import (
	"encoding/binary"
	"net"
	"strings"
)

// Only address records naming the sender are used. Service-instance names and
// unrelated records in multicast answers are not device hostnames.
func advertisedHostnames(data []byte, sender string) []ObservedHostname {
	if len(data) < 12 || data[2]&0x80 == 0 || data[3]&15 != 0 {
		return nil
	}
	questions := int(binary.BigEndian.Uint16(data[4:6]))
	count := int(binary.BigEndian.Uint16(data[6:8])) + int(binary.BigEndian.Uint16(data[8:10])) + int(binary.BigEndian.Uint16(data[10:12]))
	if questions > 64 || count > 256 {
		return nil
	}
	pos := 12
	for i := 0; i < questions; i++ {
		_, next, ok := dnsName(data, pos)
		if !ok || next+4 > len(data) {
			return nil
		}
		pos = next + 4
	}
	var result []ObservedHostname
	for i := 0; i < count; i++ {
		name, next, ok := dnsName(data, pos)
		if !ok || next+10 > len(data) {
			return result
		}
		kind, class := binary.BigEndian.Uint16(data[next:]), binary.BigEndian.Uint16(data[next+2:])&0x7fff
		ttl := binary.BigEndian.Uint32(data[next+4:])
		size := int(binary.BigEndian.Uint16(data[next+8:]))
		pos = next + 10 + size
		if pos > len(data) {
			return result
		}
		if class == 1 && ttl > 0 && ((kind == 1 && size == 4) || (kind == 28 && size == 16)) && !strings.Contains(name, "_") && net.IP(data[next+10:pos]).Equal(net.ParseIP(sender)) {
			result = append(result, ObservedHostname{sender, name, "multicast-dns"})
		}
	}
	return result
}

func dhcpHostname(options []byte) string {
	for pos := 0; pos < len(options); {
		kind := options[pos]
		pos++
		if kind == 255 {
			break
		}
		if kind == 0 {
			continue
		}
		if pos >= len(options) {
			break
		}
		size := int(options[pos])
		pos++
		if pos+size > len(options) {
			break
		}
		if kind == 12 && size > 0 {
			name := strings.TrimSuffix(strings.ToLower(string(options[pos:pos+size])), ".")
			if len(name) > 253 {
				return ""
			}
			for _, c := range name {
				if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '.') {
					return ""
				}
			}
			return name
		}
		pos += size
	}
	return ""
}
