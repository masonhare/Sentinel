package collect

import (
	"encoding/binary"
	"fmt"
	"net"
	"project-sentinel/internal/netutil"
	"strings"
	"time"
)

// ObservedIdentity records a captured IP and MAC association.
type ObservedIdentity struct{ IP, MAC string }

// ObservedHostname records a captured hostname and its attribution source.
type ObservedHostname struct{ IP, Name, Source string }

// ObservedDNS records a captured client DNS answer and its lifetime.
type ObservedDNS struct {
	ClientIP, Address, Name string
	TTL                     time.Duration
}

// PacketContext contains identity and DNS evidence extracted from a packet.
type PacketContext struct {
	SourceIP   string
	At         time.Time
	Identities []ObservedIdentity
	DNS        []ObservedDNS
	Hostnames  []ObservedHostname
}
type dnsQuestion struct {
	Name string
	At   time.Time
}

func localIP(ip string) bool {
	p := net.ParseIP(ip)
	return p != nil && !p.IsUnspecified() && (p.IsPrivate() || p.IsLinkLocalUnicast())
}
func validMAC(mac string) bool {
	return netutil.UnicastMAC(mac) != ""
}
func (c *PacketCollector) packetContext(link uint32, data []byte, src, dst, srcMAC, dstMAC string, at time.Time) (p PacketContext) {
	p = PacketContext{At: at}
	defer func() {
		if c.mapper != nil && c.mapper.strictLAN {
			p = c.lanContext(p)
		}
	}()
	if c.metadataLocal(src) {
		p.SourceIP = src
	}
	if c.metadataLocal(src) && validMAC(srcMAC) {
		p.Identities = append(p.Identities, ObservedIdentity{src, srcMAC})
	}
	if c.metadataLocal(dst) && validMAC(dstMAC) {
		p.Identities = append(p.Identities, ObservedIdentity{dst, dstMAC})
	}
	offset := 0
	switch link {
	case linkTypeEthernet:
		offset = 14
		if len(data) >= 18 && binary.BigEndian.Uint16(data[12:14]) == etherTypeVLAN {
			offset = 18
		}
	case linkTypeLinuxSLL:
		offset = 16
	case linkTypeRawIPv4:
	default:
		return p
	}
	if len(data) <= offset {
		return p
	}
	ip := data[offset:]
	udpOffset := 0
	if ip[0]>>4 == 4 {
		if len(ip) < 20 || ip[9] != 17 || binary.BigEndian.Uint16(ip[6:8])&0x3fff != 0 {
			return p
		}
		udpOffset = int(ip[0]&15) * 4
		if udpOffset < 20 {
			return p
		}
	} else if ip[0]>>4 == 6 {
		if len(ip) < 40 || ip[6] != 17 {
			return p
		}
		udpOffset = 40
	} else {
		return p
	}
	if len(ip) < udpOffset+8 {
		return p
	}
	udp := ip[udpOffset:]
	size := int(binary.BigEndian.Uint16(udp[4:6]))
	if size < 8 || size > len(udp) {
		return p
	}
	payload := udp[8:size]
	sport, dport := binary.BigEndian.Uint16(udp[:2]), binary.BigEndian.Uint16(udp[2:4])
	if (sport == 5353 || sport == 5355) && c.metadataLocal(src) {
		hosts := advertisedHostnames(payload, src)
		if sport == 5355 {
			for i := range hosts {
				hosts[i].Source = "llmnr"
			}
		}
		p.Hostnames = append(p.Hostnames, hosts...)
	}
	// DHCP OFFER/ACK explicitly correlates yiaddr with the client's chaddr.
	if sport == 67 && dport == 68 && len(payload) >= 240 && payload[0] == 2 && payload[1] == 1 && payload[2] == 6 && binary.BigEndian.Uint32(payload[236:240]) == 0x63825363 {
		address := net.IP(payload[16:20]).String()
		mac := net.HardwareAddr(payload[28:34]).String()
		if c.metadataLocal(address) && validMAC(mac) {
			p.Identities = append(p.Identities, ObservedIdentity{address, mac})
		}
	}
	if ((sport == 68 && dport == 67) || (sport == 67 && dport == 68)) && len(payload) >= 240 && payload[1] == 1 && payload[2] == 6 && binary.BigEndian.Uint32(payload[236:240]) == 0x63825363 {
		address := src
		if payload[0] == 2 {
			address = net.IP(payload[16:20]).String()
		}
		if c.metadataLocal(address) {
			if name := dhcpHostname(payload[240:]); name != "" {
				p.Hostnames = append(p.Hostnames, ObservedHostname{address, name, "dhcp"})
			}
		}
	}
	if (sport != 53 && dport != 53) || len(payload) < 12 || binary.BigEndian.Uint16(payload[4:6]) != 1 {
		return p
	}
	name, pos, ok := dnsName(payload, 12)
	if !ok || pos+4 > len(payload) {
		return p
	}
	typ := binary.BigEndian.Uint16(payload[pos : pos+2])
	if (typ != 1 && typ != 28) || binary.BigEndian.Uint16(payload[pos+2:pos+4]) != 1 || payload[2]&0x78 != 0 {
		return p
	}
	pos += 4
	id := binary.BigEndian.Uint16(payload[:2])
	response := payload[2]&0x80 != 0
	if !response && dport == 53 && c.metadataLocal(src) {
		if c.dnsQuestions == nil || len(c.dnsQuestions) > 4096 {
			c.dnsQuestions = map[string]dnsQuestion{}
		}
		c.dnsQuestions[fmt.Sprintf("%s|%s|%d|%d", src, dst, sport, id)] = dnsQuestion{name, at}
		return p
	}
	if !response || sport != 53 || payload[3]&15 != 0 {
		return p
	}
	key := fmt.Sprintf("%s|%s|%d|%d", dst, src, dport, id)
	question, ok := c.dnsQuestions[key]
	if !ok || question.Name != name || at.Before(question.At) || at.Sub(question.At) > 30*time.Second {
		return p
	}
	delete(c.dnsQuestions, key)
	allowed := map[string]bool{name: true}
	ttlLimit := time.Hour
	count := int(binary.BigEndian.Uint16(payload[6:8]))
	if count > 256 {
		return p
	}
	for i := 0; i < count; i++ {
		owner, next, ok := dnsName(payload, pos)
		if !ok || next+10 > len(payload) {
			break
		}
		kind := binary.BigEndian.Uint16(payload[next : next+2])
		class := binary.BigEndian.Uint16(payload[next+2 : next+4])
		ttl := time.Duration(binary.BigEndian.Uint32(payload[next+4:next+8])) * time.Second
		length := int(binary.BigEndian.Uint16(payload[next+8 : next+10]))
		start := next + 10
		pos = start + length
		if pos > len(payload) {
			break
		}
		if !allowed[owner] || class != 1 {
			continue
		}
		if ttl < ttlLimit {
			ttlLimit = ttl
		}
		if kind == 5 {
			canonical, _, ok := dnsName(payload, start)
			if ok {
				allowed[canonical] = true
			}
			continue
		}
		if (kind == 1 && length == 4) || (kind == 28 && length == 16) {
			if ttlLimit > 0 {
				p.DNS = append(p.DNS, ObservedDNS{dst, net.IP(payload[start:pos]).String(), name, ttlLimit})
			}
		}
	}
	return p
}

func dnsName(data []byte, start int) (string, int, bool) {
	pos, next := start, -1
	labels := []string{}
	visited := map[int]bool{}
	for steps := 0; steps < 64; steps++ {
		if pos >= len(data) || pos < 0 || visited[pos] {
			return "", 0, false
		}
		visited[pos] = true
		n := int(data[pos])
		pos++
		if n == 0 {
			if next < 0 {
				next = pos
			}
			name := strings.ToLower(strings.Join(labels, "."))
			return name, next, name != "" && len(name) <= 253
		}
		if n&0xc0 == 0xc0 {
			if pos >= len(data) {
				return "", 0, false
			}
			if next < 0 {
				next = pos + 1
			}
			pos = (n&63)<<8 | int(data[pos])
			continue
		}
		if n > 63 || pos+n > len(data) {
			return "", 0, false
		}
		label := string(data[pos : pos+n])
		for _, r := range label {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
				return "", 0, false
			}
		}
		labels = append(labels, label)
		pos += n
	}
	return "", 0, false
}

func (c *PacketCollector) metadataLocal(ip string) bool {
	if c.mapper != nil && c.mapper.strictLAN {
		return c.mapper.IsLocal(ip)
	}
	return localIP(ip)
}
func (c *PacketCollector) lanContext(p PacketContext) PacketContext {
	if !c.mapper.IsLocal(p.SourceIP) {
		p.SourceIP = ""
	}
	identities := p.Identities[:0]
	for _, i := range p.Identities {
		if c.mapper.IsLocal(i.IP) {
			identities = append(identities, i)
		}
	}
	p.Identities = identities
	names := p.Hostnames[:0]
	for _, n := range p.Hostnames {
		if c.mapper.IsLocal(n.IP) {
			names = append(names, n)
		}
	}
	p.Hostnames = names
	bindings := p.DNS[:0]
	for _, b := range p.DNS {
		if c.mapper.IsLocal(b.ClientIP) {
			bindings = append(bindings, b)
		}
	}
	p.DNS = bindings
	return p
}
