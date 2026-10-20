package discovery

import (
	"context"
	"encoding/binary"
	"net"
	"strings"
	"time"
)

var serviceQuestions = []string{"_ipp._tcp.local", "_ipps._tcp.local", "_printer._tcp.local", "_pdl-datastream._tcp.local", "_scanner._tcp.local", "_uscan._tcp.local", "_uscans._tcp.local", "_googlecast._tcp.local", "_airplay._tcp.local", "_raop._tcp.local", "_hap._tcp.local", "_androidtvremote2._tcp.local", "_device-info._tcp.local"}

type serviceRecord struct {
	name, target string
	port         int
	txt          map[string]string
}

// Unicast queries are sent only to the device being identified. TXT records are
// accepted only for a service whose SRV target resolves to that device's address.
func advertisedServices(ctx context.Context, ip, hostname string) []Advertisement {
	if net.ParseIP(ip).To4() == nil {
		return nil
	}
	body := make([]byte, 12)
	binary.BigEndian.PutUint16(body[4:6], uint16(len(serviceQuestions)))
	for _, name := range serviceQuestions {
		for _, part := range strings.Split(name, ".") {
			body = append(body, byte(len(part)))
			body = append(body, part...)
		}
		body = append(body, 0, 0, 12, 0x80, 1)
	}
	connection, err := (&net.Dialer{Timeout: 200 * time.Millisecond}).DialContext(ctx, "udp4", net.JoinHostPort(ip, "5353"))
	if err != nil {
		return nil
	}
	defer connection.Close()
	deadline := time.Now().Add(600 * time.Millisecond)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	connection.SetDeadline(deadline)
	if _, err = connection.Write(body); err != nil {
		return nil
	}
	buffer := make([]byte, 8192)
	var result []Advertisement
	for i := 0; i < 8; i++ {
		n, err := connection.Read(buffer)
		if err != nil {
			break
		}
		result = append(result, parseServiceAdvertisements(buffer[:n], ip, hostname)...)
	}
	return result
}
func parseServiceAdvertisements(data []byte, ip, hostname string) []Advertisement {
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
	records := map[string]*serviceRecord{}
	addresses := map[string]bool{}
	instances := map[string]string{}
	get := func(name string) *serviceRecord {
		if records[name] == nil {
			records[name] = &serviceRecord{name: name, txt: map[string]string{}}
		}
		return records[name]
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
