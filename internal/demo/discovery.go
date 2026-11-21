package demo

import (
	"context"
	"fmt"
	"net"
	"project-sentinel/internal/discovery"
	"time"
)

// identityEvidence supplies protocol-shaped fixture responses. The production
// classifier processes these using exactly the same rules as network responses.
func identityEvidence(index int, now time.Time) discovery.Evidence {
	d := population(index)
	c := clinicCatalog[index]
	f := discovery.Fingerprint{Engine: "native", Model: c.Model, Services: c.Services}
	switch index {
	case 0:
		f.Advertisements = []discovery.Advertisement{{Service: "_workstation._tcp.local"}}
	case 1:
		f.Advertisements = []discovery.Advertisement{{Service: "_ipp._tcp.local"}}
	case 2:
		f.Advertisements = []discovery.Advertisement{{Service: "_hap._tcp.local", CategoryHint: "10"}}
	case 3:
		f.Model = c.Model
	case 4:
		f.Model = c.Model
	case 5:
		f.DeviceType = "urn:schemas-upnp-org:device:InternetGatewayDevice:1"
	case 6:
		f.Advertisements = []discovery.Advertisement{{Service: "_hap._tcp.local", CategoryHint: "31"}}
	case 7:
		f.Advertisements = []discovery.Advertisement{{Service: "_smb._tcp.local"}}
	case 8:
		f.Model = ""
		f.Services = nil
	}
	return discovery.Evidence{IP: d.ID, Name: d.Name, Source: "multicast-dns",
		MAC: c.MAC, Checked: now,
		PresenceChecked: true, Reachable: true, Ports: []int{d.Port}, Fingerprint: f}
}

// DiscoveryInputs replaces only OS/network reads. No real LAN access occurs.
// Search and probe progress is published by the production discovery engine.
func (s *Source) DiscoveryInputs() discovery.Inputs {
	return discovery.Inputs{
		Changes:   s.changeEvents(),
		Networks:  func() []*net.IPNet { _, n, _ := net.ParseCIDR("10.77.0.0/24"); return []*net.IPNet{n} },
		Neighbors: func(context.Context) map[string]string { return map[string]string{} },
		Local:     func(context.Context, []*net.IPNet) []discovery.Evidence { return nil },
		Probe: func(ctx context.Context, ip string) discovery.Evidence {
			// Simulate network lookup latency at the input boundary. The shared
			// engine owns queues, four-worker concurrency, progress and timeouts.
			delay := 3 * time.Second
			for _, d := range s.active() {
				i := populationIndex(d.ID)
				if d.ID == ip {
					delay += time.Duration(i%3) * time.Second
					break
				}
			}
			select {
			case <-ctx.Done():
				return discovery.Evidence{IP: ip}
			case <-time.After(delay):
			}
			for _, d := range s.active() {
				i := populationIndex(d.ID)
				if d.ID == ip {
					return identityEvidence(i, time.Now().UTC())
				}
			}
			return discovery.Evidence{IP: ip, Checked: time.Now().UTC(), PresenceChecked: true}
		},
		Search: func(ctx context.Context, scopes []string, progress func(int, int)) []discovery.Evidence {
			result := []discovery.Evidence{}
			targets := []string{}
			for slot := 1; slot <= 254; slot++ {
				target := fmt.Sprintf("10.77.0.%d", slot)
				for _, scope := range scopes {
					if _, n, err := net.ParseCIDR(scope); err == nil && n.Contains(net.ParseIP(target)) {
						ip := net.ParseIP(target).To4()
						last := append(net.IP(nil), n.IP.To4()...)
						for i := range last {
							last[i] |= ^n.Mask[i]
						}
						if !ip.Equal(n.IP) && !ip.Equal(last) {
							targets = append(targets, target)
						}
						break
					}
				}
			}
			progress(0, len(targets))
			for index, target := range targets {
				select {
				case <-ctx.Done():
					return result
				case <-time.After(8 * time.Millisecond):
				}
				for _, d := range s.active() {
					i := populationIndex(d.ID)
					if d.ID == target {
						// A search response establishes presence, not the answers to
						// name/model queries that are still in flight.
						result = append(result, discovery.Evidence{IP: d.ID,
							MAC:     clinicCatalog[i].MAC,
							Checked: time.Now().UTC(), PresenceChecked: true, Reachable: true})
					}
				}
				progress(index+1, len(targets))
			}
			return result
		},
	}
}
