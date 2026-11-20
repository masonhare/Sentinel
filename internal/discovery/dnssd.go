package discovery

import (
	"context"
	"encoding/binary"
	"net"
	"project-sentinel/internal/cleanup"
	"strings"
	"time"
)

var serviceQuestions = []string{"_ipp._tcp.local", "_ipps._tcp.local", "_printer._tcp.local", "_pdl-datastream._tcp.local", "_scanner._tcp.local", "_uscan._tcp.local", "_uscans._tcp.local", "_googlecast._tcp.local", "_airplay._tcp.local", "_raop._tcp.local", "_hap._tcp.local", "_androidtvremote2._tcp.local", "_device-info._tcp.local", "_smb._tcp.local", "_afpovertcp._tcp.local", "_workstation._tcp.local", "_http._tcp.local", "_https._tcp.local"}

type serviceRecord struct {
	name, target string
	port         int
	txt          map[string]string
}

// Ask the endpoint directly, then use standard multicast service discovery on
// its routed interface. Replies still need SRV/address ownership evidence.
func advertisedServices(ctx context.Context, ip, hostname string) []Advertisement {
	if net.ParseIP(ip).To4() == nil {
		return nil
	}
	result := queryServices(ctx, ip, hostname, false)
	if ctx.Err() == nil {
		result = MergeAdvertisements(result, queryServices(ctx, ip, hostname, true))
	}
	return result
}
func serviceQuestion(name string) []byte {
	body := make([]byte, 12)
	body[5] = 1
	for _, part := range strings.Split(name, ".") {
		body = append(body, byte(len(part)))
		body = append(body, part...)
	}
	return append(body, 0, 0, 12, 0x80, 1) // PTR, IN with the unicast-response bit.
}
func queryServices(ctx context.Context, ip, hostname string, multicast bool) []Advertisement {
	route, err := (&net.Dialer{Timeout: 200 * time.Millisecond}).DialContext(ctx, "udp4", net.JoinHostPort(ip, "5353"))
	if err != nil {
		return nil
	}
	local := route.LocalAddr().(*net.UDPAddr).IP
	cleanup.Close(route)
	var connection *net.UDPConn
	if multicast {
		interfaces, _ := net.Interfaces()
		for _, iface := range interfaces {
			addresses, _ := iface.Addrs()
			for _, address := range addresses {
				host, _, _ := net.ParseCIDR(address.String())
				if host.Equal(local) {
					connection, _ = net.ListenMulticastUDP("udp4", &iface, &net.UDPAddr{IP: net.ParseIP("224.0.0.251"), Port: 5353})
					break
				}
			}
			if connection != nil {
				break
			}
		}
	}
	if connection == nil {
		connection, err = net.ListenUDP("udp4", &net.UDPAddr{IP: local})
		if err != nil {
			return nil
		}
	}
	defer cleanup.Close(connection)
	stop := context.AfterFunc(ctx, func() { cleanup.Close(connection) })
	defer stop()
	wait := 600 * time.Millisecond
	destination := &net.UDPAddr{IP: net.ParseIP(ip), Port: 5353}
	if multicast {
		wait = 1200 * time.Millisecond
		destination.IP = net.ParseIP("224.0.0.251")
	}
	deadline := time.Now().Add(wait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := connection.SetDeadline(deadline); err != nil {
		return nil
	}
	for _, name := range serviceQuestions {
		if _, err = connection.WriteToUDP(serviceQuestion(name), destination); err != nil {
			return nil
		}
	}
	return readServiceAdvertisements(connection, ip, hostname)
}
func readServiceAdvertisements(connection *net.UDPConn, ip, hostname string) []Advertisement {
	buffer := make([]byte, 8192)
	messages := [][]byte{}
	for i := 0; i < 64; i++ {
		n, peer, err := connection.ReadFromUDP(buffer)
		if err != nil {
			break
		}
		if !peer.IP.Equal(net.ParseIP(ip)) || n < 12 || buffer[2]&0x80 == 0 {
			continue
		}
		messages = append(messages, append([]byte(nil), buffer[:n]...))
	}
	return parseServiceMessages(messages, ip, hostname)
}
func parseServiceAdvertisements(data []byte, ip, hostname string) []Advertisement {
	return parseServiceMessages([][]byte{data}, ip, hostname)
}
func parseServiceMessages(messages [][]byte, ip, hostname string) []Advertisement {
	records := map[string]*serviceRecord{}
	addresses := map[string]bool{}
	instances := map[string]string{}
	get := func(name string) *serviceRecord {
		if records[name] == nil {
			records[name] = &serviceRecord{name: name, txt: map[string]string{}}
		}
		return records[name]
	}
	for _, data := range messages {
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
			_, next, ok := dnsLabel(data, pos)
			if !ok || next+4 > len(data) {
				return nil
			}
			pos = next + 4
		}
		for i := 0; i < count; i++ {
			owner, next, ok := dnsLabel(data, pos)
			if !ok || next+10 > len(data) {
				return nil
			}
			kind := binary.BigEndian.Uint16(data[next:])
			class := binary.BigEndian.Uint16(data[next+2:]) & 0x7fff
			ttl := binary.BigEndian.Uint32(data[next+4:])
			size := int(binary.BigEndian.Uint16(data[next+8:]))
			start := next + 10
			pos = start + size
			if pos > len(data) {
				return nil
			}
			if class != 1 || ttl == 0 {
				continue
			}
			switch kind {
			case 1, 28:
				if (kind == 1 && size == 4) || (kind == 28 && size == 16) {
					if net.IP(data[start:pos]).Equal(net.ParseIP(ip)) {
						addresses[owner] = true
					}
				}
			case 12:
				for _, service := range serviceQuestions {
					if owner == service {
						instance, end, ok := dnsLabel(data, start)
						if ok && end <= pos {
							instances[instance] = service
						}
					}
				}
			case 33:
				if size >= 7 {
					record := get(owner)
					target, end, ok := dnsLabel(data, start+6)
					if ok && end <= pos {
						record.target = target
						record.port = int(binary.BigEndian.Uint16(data[start+4 : start+6]))
					}
				}
			case 16:
				record := get(owner)
				for cursor := start; cursor < pos; {
					length := int(data[cursor])
					cursor++
					if cursor+length > pos {
						return nil
					}
					part := string(data[cursor : cursor+length])
					cursor += length
					if key, value, ok := strings.Cut(part, "="); ok {
						record.txt[strings.ToLower(key)] = cleanEvidence(value)
					}
				}
			}
		}
	}
	result := []Advertisement{}
	hostname = strings.ToLower(strings.TrimSuffix(hostname, "."))
	for instance, service := range instances {
		record := records[instance]
		if record == nil || record.target == "" || (!addresses[record.target] && (hostname == "" || record.target != hostname)) {
			continue
		}
		ad := Advertisement{Service: service}
		if service == "_hap._tcp.local" {
			ad.CategoryHint = record.txt["ci"]
		}
		for _, key := range []string{"ty", "md", "model"} {
			if record.txt[key] != "" {
				ad.Model = record.txt[key]
				break
			}
		}
		if product := record.txt["product"]; ad.Model == "" && product != "" {
			ad.Model = strings.Trim(product, "()")
		}
		for _, key := range []string{"fn", "name"} {
			if record.txt[key] != "" {
				ad.Name = record.txt[key]
				break
			}
		}
		if ad.Name == "" {
			ad.Name = cleanEvidence(strings.TrimSuffix(instance, "."+service))
		}
		for _, key := range []string{"manufacturer", "mfg"} {
			if record.txt[key] != "" {
				ad.Manufacturer = record.txt[key]
				break
			}
		}
		result = append(result, ad)
	}
	return result
}
