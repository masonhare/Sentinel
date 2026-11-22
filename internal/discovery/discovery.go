// Package discovery enriches observed on-link devices using bounded local probes.
package discovery

import (
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"project-sentinel/internal/cleanup"
	"project-sentinel/internal/core"
	"project-sentinel/internal/netutil"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed oui.tsv
var registry string
var vendors = func() map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(registry, "\n") {
		if p := strings.SplitN(strings.TrimSpace(line), "\t", 2); len(p) == 2 {
			m[p[0]] = p[1]
		}
	}
	return m
}()

// Vendor returns a registry match or the private-address marker for a valid device MAC.
func Vendor(mac string) string {
	h, err := net.ParseMAC(netutil.UnicastMAC(mac))
	if err != nil || len(h) != 6 || h[0]&1 != 0 {
		return ""
	}
	if h[0]&2 != 0 {
		return "Private/randomized MAC"
	}
	return vendors[strings.ToUpper(strings.ReplaceAll(h[:3].String(), ":", ""))]
}

// Evidence groups observed identification and reachability information.
type Evidence struct {
	IP, Name, Source, Label string
	MAC                     string
	Reachable               bool
	PresenceChecked         bool
	Fingerprint             Fingerprint
	Ports                   []int
	Checked                 time.Time
}

// Sink receives observed device identification evidence.
type Sink interface {
	Enrich(context.Context, Evidence) error
}

// Run fingerprints observed endpoints independently of the broader subnet sweep.
// One slow sweep must not prevent known devices from receiving identities.
func Run(ctx context.Context, devices core.DeviceReader, sink Sink) {
	var once sync.Once
	var local Fingerprint
	RunWithInputs(ctx, devices, sink, Inputs{
		Networks: localNetworks, Neighbors: neighbors, Probe: probe, Search: nativeSweepWithProgress,
		Local: func(ctx context.Context, nets []*net.IPNet) []Evidence {
			once.Do(func() { local = localProfile(ctx) })
			return localEvidence(LocalInterfaces(), nets, local, time.Now().UTC())
		},
	})
}

func localNetworks() []*net.IPNet {
	var result []*net.IPNet
	interfaces, _ := net.Interfaces()
	for _, i := range interfaces {
		if selected := os.Getenv("SENTINEL_DISCOVERY_INTERFACE_INDEX"); selected != "" && strconv.Itoa(i.Index) != selected {
			continue
		}
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, _ := i.Addrs()
		for _, a := range addresses {
			if n, ok := a.(*net.IPNet); ok {
				result = append(result, n)
			}
		}
	}
	return result
}

// CaptureNetworks snapshots the selected active capture interface's prefixes.
func CaptureNetworks() []*net.IPNet                     { return localNetworks() }
func onLink(address string, networks []*net.IPNet) bool { return core.HostOnLAN(address, networks) }
func probe(ctx context.Context, ip string) Evidence {
	portResults := make(chan Evidence, 1)
	go func() { portResults <- inspectPorts(ctx, ip) }()
	e := Evidence{IP: ip, Checked: time.Now().UTC(), Fingerprint: Fingerprint{Engine: "native"}}
	// A positive reply is evidence of presence. Silence is only a failed check,
	// never proof that a sleeping or firewalled device is powered off.
	presenceCtx, presenceCancel := context.WithTimeout(ctx, time.Second)
	e.Reachable = ping(presenceCtx, ip)
	presenceCancel()
	e.PresenceChecked = ctx.Err() == nil
	if local, ok := LocalInterfaces()[net.ParseIP(ip).String()]; ok {
		e.MAC = local.MAC
		e.Reachable = true
	}
	for _, network := range localNetworks() {
		if network.IP.Equal(net.ParseIP(ip)) {
			if name, err := os.Hostname(); err == nil && validName(name) {
				e.Name, e.Source = name, "local-host"
				e.Fingerprint = localProfile(ctx)
				e.Fingerprint.LocalMAC = e.MAC
			}
		}
	}
	lookup, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	names, _ := net.DefaultResolver.LookupAddr(lookup, ip)
	cancel()
	for _, name := range names {
		if e.Name == "" && validName(name) {
			e.Name, e.Source = strings.TrimSuffix(name, "."), "reverse-dns"
			break
		}
	}
	if e.Name == "" {
		e.Name = multicastPTR(ctx, ip)
		if e.Name != "" {
			e.Source = "mdns-query"
			e.Reachable = true
		}
	}
	{
		profile := upnpProfile(ctx, ip)
		if profile.Name != "" || profile.Model != "" || profile.DeviceType != "" {
			e.Reachable = true
		}
		e.Fingerprint.DeviceType = cleanEvidence(profile.DeviceType)
		if profile.Name != "" || profile.Model != "" {
			e.Fingerprint.Advertisements = append(e.Fingerprint.Advertisements, Advertisement{Service: "upnp", Name: cleanEvidence(profile.Name), Model: cleanEvidence(profile.Model), Manufacturer: cleanEvidence(profile.Manufacturer)})
		}
		if profile.Model != "" {
			e.Fingerprint.Model = cleanEvidence(profile.Model)
		}
		if profile.Manufacturer != "" {
			e.Fingerprint.Manufacturer = cleanEvidence(profile.Manufacturer)
		}
		if e.Name == "" && profile.Name != "" {
			e.Name = profile.Name
			e.Source = "upnp"
		}
	}
	e.Fingerprint.Advertisements = append(e.Fingerprint.Advertisements, advertisedServices(ctx, ip, e.Name)...)
	if len(e.Fingerprint.Advertisements) > 0 {
		e.Reachable = true
	}
	for _, ad := range e.Fingerprint.Advertisements {
		if e.Fingerprint.Model == "" {
			e.Fingerprint.Model = ad.Model
		}
		if e.Name == "" && ad.Name != "" {
			e.Name, e.Source = ad.Name, "dns-sd"
		}
	}
	// Service ports are checked alongside metadata lookup, so a slow DNS/UPnP
	// query cannot consume the entire endpoint budget before service inspection.
	p := <-portResults
	e.Ports = p.Ports
	e.Reachable = e.Reachable || p.Reachable
	e.Fingerprint.Services = append(e.Fingerprint.Services, p.Fingerprint.Services...)
	e.Fingerprint.Advertisements = MergeAdvertisements(e.Fingerprint.Advertisements, p.Fingerprint.Advertisements)
	e.Fingerprint.Evidence = append(e.Fingerprint.Evidence, p.Fingerprint.Evidence...)
	if p.Fingerprint.Model != "" {
		e.Fingerprint.Model = p.Fingerprint.Model
	}
	if ctx.Err() != nil {
		e.Fingerprint.Error = "Identification time limit reached; some metadata sources may be incomplete."
	}
	e.Label = Classify(e.Name, e.Fingerprint, e.Ports, "").Category
	return e
}
func inspectPorts(ctx context.Context, ip string) Evidence {
	e := Evidence{}
	for _, port := range []int{22, 80, 443, 554, 631, 8080, 8443, 8008, 8009, 8883, 1883, 445, 139, 9100} {
		if ctx.Err() != nil {
			break
		}
		c, err := (&net.Dialer{Timeout: 180 * time.Millisecond}).DialContext(ctx, "tcp", net.JoinHostPort(ip, strconv.Itoa(port)))
		if err == nil {
			e.Reachable = true
			e.Ports = append(e.Ports, port)
			cleanup.Close(c)
			if service := inspectService(ctx, ip, port); service != nil {
				e.Fingerprint.Services = append(e.Fingerprint.Services, *service)
			}
			if port == 631 {
				if values := printerAttributes(ctx, ip, port); len(values) > 0 {
					e.Fingerprint.Advertisements = append(e.Fingerprint.Advertisements, Advertisement{Service: "ipp", Model: values["printer-make-and-model"], Name: values["printer-name"]})
					if values["printer-make-and-model"] != "" {
						e.Fingerprint.Model = values["printer-make-and-model"]
					}
					e.Fingerprint.Evidence = append(e.Fingerprint.Evidence, "Printer model returned by IPP Get-Printer-Attributes")
				}
			}
		}
	}
	return e
}
func validName(name string) bool {
	name = strings.TrimSuffix(name, ".")
	if len(name) == 0 || len(name) > 253 || net.ParseIP(name) != nil {
		return false
	}
	for _, c := range name {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '.' || c == '_') {
			return false
		}
	}
	return true
}

// InspectDevice reads native metadata for a directly connected local IP only.
// It does not write traffic observations, labels or baseline data.
func InspectDevice(ctx context.Context, ip string) (Evidence, error) {
	if !onLink(ip, localNetworks()) {
		return Evidence{}, errors.New("device is outside the active local network")
	}
	bounded, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return probe(bounded, ip), nil
}

func multicastPTR(ctx context.Context, address string) string {
	ip := net.ParseIP(address).To4()
	if ip == nil {
		return ""
	}
	owner := strconv.Itoa(int(ip[3])) + "." + strconv.Itoa(int(ip[2])) + "." + strconv.Itoa(int(ip[1])) + "." + strconv.Itoa(int(ip[0])) + ".in-addr.arpa"
	msg := make([]byte, 12)
	msg[5] = 1
	for _, part := range strings.Split(owner, ".") {
		msg = append(msg, byte(len(part)))
		msg = append(msg, part...)
	}
	msg = append(msg, 0, 0, 12, 0x80, 1)
	route, err := (&net.Dialer{Timeout: 200 * time.Millisecond}).DialContext(ctx, "udp4", net.JoinHostPort(address, "5353"))
	if err != nil {
		return ""
	}
	local := route.LocalAddr().(*net.UDPAddr).IP
	cleanup.Close(route)
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: local})
	if err != nil {
		return ""
	}
	defer cleanup.Close(conn)
	stop := context.AfterFunc(ctx, func() { cleanup.Close(conn) })
	defer stop()
	deadline := time.Now().Add(1200 * time.Millisecond)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return ""
	}
	if _, err = conn.WriteToUDP(msg, &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}); err != nil {
		return ""
	}
	buf := make([]byte, 4096)
	for ctx.Err() == nil {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			return ""
		}
		if !from.IP.Equal(ip) || from.Port != 5353 {
			continue
		}
		if name := ptrAnswer(buf[:n], owner); name != "" {
			return name
		}
	}
	return ""
}
func dnsLabel(data []byte, pos int) (string, int, bool) {
	var parts []string
	next := -1
	seen := map[int]bool{}
	for i := 0; i < 64; i++ {
		if pos < 0 || pos >= len(data) || seen[pos] {
			return "", 0, false
		}
		seen[pos] = true
		n := int(data[pos])
		pos++
		if n == 0 {
			if next < 0 {
				next = pos
			}
			return strings.ToLower(strings.Join(parts, ".")), next, true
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
		parts = append(parts, string(data[pos:pos+n]))
		pos += n
	}
	return "", 0, false
}
func ptrAnswer(data []byte, owner string) string {
	if len(data) < 12 || data[2]&0x80 == 0 || data[3]&15 != 0 {
		return ""
	}
	q := int(binary.BigEndian.Uint16(data[4:6]))
	count := int(binary.BigEndian.Uint16(data[6:8]))
	if q > 64 || count > 256 {
		return ""
	}
	pos := 12
	for i := 0; i < q; i++ {
		_, next, ok := dnsLabel(data, pos)
		if !ok || next+4 > len(data) {
			return ""
		}
		pos = next + 4
	}
	for i := 0; i < count; i++ {
		name, next, ok := dnsLabel(data, pos)
		if !ok || next+10 > len(data) {
			return ""
		}
		size := int(binary.BigEndian.Uint16(data[next+8:]))
		pos = next + 10 + size
		if pos > len(data) {
			return ""
		}
		if name == owner && binary.BigEndian.Uint16(data[next:]) == 12 && binary.BigEndian.Uint16(data[next+2:])&0x7fff == 1 && binary.BigEndian.Uint32(data[next+4:]) > 0 {
			value, end, ok := dnsLabel(data, next+10)
			if ok && end <= pos && validName(value) {
				return value
			}
		}
	}
	return ""
}
