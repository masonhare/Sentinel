package httpapi

import (
	"net"
	"project-sentinel/internal/discovery"
	"sort"
	"strings"
)

func endpointMAC(raw string) string {
	mac, err := net.ParseMAC(raw)
	if err != nil || len(mac) != 6 || mac[0]&1 != 0 || mac.String() == "00:00:00:00:00:00" {
		return ""
	}
	return mac.String()
}

// Modified EUI-64 reverses the U/L bit and inserts ff:fe into a 48-bit MAC
// (RFC 4291 Appendix A). Require that exact MAC in captured evidence as well;
// an address string alone is not sufficient proof of device ownership.
func ipv6EndpointMAC(address string) string {
	ip := net.ParseIP(strings.Split(address, "%")[0])
	if ip == nil || ip.To4() != nil || ip.IsMulticast() || ip.IsUnspecified() || ip[11] != 0xff || ip[12] != 0xfe {
		return ""
	}
	return endpointMAC(net.HardwareAddr{ip[8] ^ 2, ip[9], ip[10], ip[13], ip[14], ip[15]}.String())
}

func corroboratedEndpoints(devices []DeviceResponse, owners map[string][]int) map[int]string {
	anchored := map[string]bool{}
	chosen := map[int]string{}
	for i, d := range devices {
		mac := ipv6EndpointMAC(d.DeviceID)
		if mac == "" {
			continue
		}
		for _, observed := range d.MACAddresses {
			if endpointMAC(observed) == mac {
				chosen[i] = mac
				anchored[mac] = true
				break
			}
		}
	}
	for i, d := range devices {
		ip := net.ParseIP(d.DeviceID)
		if ip == nil || ip.To4() == nil {
			continue
		}
		matches := map[string]bool{}
		for _, observed := range d.MACAddresses {
			mac := endpointMAC(observed)
			if !anchored[mac] {
				continue
			}
			v4Owners := map[string]bool{}
			for _, index := range owners[mac] {
				if p := net.ParseIP(devices[index].DeviceID); p != nil && p.To4() != nil {
					v4Owners[p.String()] = true
				}
			}
			if len(v4Owners) == 1 {
				matches[mac] = true
			}
		}
		if len(matches) == 1 {
			for mac := range matches {
				chosen[i] = mac
			}
		}
	}
	return chosen
}

// Grouping never rewrites stored identities. Local OS address assignments are
// stronger evidence than historical frame MACs; matching names alone are not.
func annotateDeviceAddresses(devices []DeviceResponse, localMaps ...map[string]discovery.LocalInterface) {
	local := map[string]discovery.LocalInterface{}
	if len(localMaps) > 0 {
		local = localMaps[0]
	}
	owners := map[string][]int{}
	for i := range devices {
		devices[i].IdentityGroup = ""
		devices[i].RelatedAddresses = nil
		devices[i].SharedMACAddresses = nil
		devices[i].HistoricalMACAddresses = nil
		devices[i].IdentityWarnings = nil
		devices[i].CurrentLocalHost = false
		seen := map[string]bool{}
		for _, raw := range devices[i].MACAddresses {
			mac := endpointMAC(raw)
			if mac != "" && !seen[mac] {
				owners[mac] = append(owners[mac], i)
				seen[mac] = true
			}
		}
	}
	shared := map[string]bool{}
	for mac, indices := range owners {
		// Many IPv6/privacy addresses or past DHCP addresses do not prove proxying.
		// Require evidence that this MAC repeatedly co-occurs with distinct peers.
		otherMACs := map[string]bool{}
		for _, i := range indices {
			for _, raw := range devices[i].MACAddresses {
				other := endpointMAC(raw)
				if other != "" && other != mac {
					otherMACs[other] = true
				}
			}
		}
		shared[mac] = len(indices) > 4 && len(otherMACs) >= 3
	}
	trustedLocal := map[string]string{}
	// All current OS-assigned interfaces belong to this scanner host, including
	// virtual adapters with unrelated MACs. Choose a stable key from the current
	// assignments, never from a hostname, vendor prefix or observed frame MAC.
	localKey := ""
	for _, iface := range local {
		if mac := endpointMAC(iface.MAC); mac != "" && (localKey == "" || mac < localKey) {
			localKey = mac
		}
	}
	for i := range devices {
		d := &devices[i]
		ip := net.ParseIP(strings.Split(d.DeviceID, "%")[0])
		if ip == nil {
			continue
		}
		if iface, ok := local[ip.String()]; ok && endpointMAC(iface.MAC) != "" {
			mac := endpointMAC(iface.MAC)
			d.CurrentLocalHost = true
			d.Status, d.StatusReason = "online", "This address is currently assigned to an active interface on this computer."
			d.IdentityGroup = "local:" + localKey
			trustedLocal[mac] = localKey
			// Only the OS-assigned interface MAC is current here. Old frame associations
			// remain available as history, including IPs previously used by other hosts.
			for _, raw := range d.MACAddresses {
				if value := endpointMAC(raw); value != "" && value != mac {
					d.HistoricalMACAddresses = append(d.HistoricalMACAddresses, value)
				}
			}
			d.MAC = mac
			d.MACAddresses = []string{mac}
			d.Vendor = discovery.Vendor(mac)
			if d.NameSource != "manual" && iface.Name != "" {
				d.Name, d.NameSource = iface.Name, "local-host"
			}
			if len(d.HistoricalMACAddresses) > 0 {
				d.IdentityWarnings = append(d.IdentityWarnings, "This address has older MAC associations. Its traffic and findings include address history and may include previous address users.")
			}
		}
	}
	// Previously OS-identified addresses may join the current local interface.
	// A matching hostname or an incidental frame MAC is never sufficient.
	for mac := range trustedLocal {
		shared[mac] = false
	}
	for i := range devices {
		d := &devices[i]
		if d.CurrentLocalHost {
			continue
		}
		if d.Fingerprint != nil && d.Fingerprint.LocalCategory != "" && (d.Fingerprint.LocalMAC != "" || d.NameSource == "local-host" || d.NameSource == "historical-local-host") {
			mac := endpointMAC(d.Fingerprint.LocalMAC)
			if mac == "" { // Compatibility with profiles recorded before localMac existed.
				for _, raw := range d.MACAddresses {
					value := endpointMAC(raw)
					if trustedLocal[value] != "" {
						if mac != "" && mac != value {
							mac = ""
							break
						}
						mac = value
					}
				}
			}
			if trustedLocal[mac] != "" {
				other := []string{}
				for _, raw := range d.MACAddresses {
					value := endpointMAC(raw)
					if value != "" && value != mac && !shared[value] {
						other = append(other, value)
					}
				}
				if len(other) == 0 {
					d.IdentityGroup = "local:" + trustedLocal[mac]
					d.IdentityWarnings = append(d.IdentityWarnings, "Previously assigned to this computer; this address is not currently assigned to its interface.")
				}
			}
			if d.NameSource == "local-host" {
				d.NameSource = "historical-local-host"
			}
			if d.Identification != nil {
				copy := *d.Identification
				copy.Confidence = "historical local system"
				copy.Evidence = append(append([]string{}, copy.Evidence...), "Local hardware identity was recorded previously, not verified as a current assignment of this address.")
				d.Identification = &copy
			}
		}
	}
	candidates := map[string][]int{}
	endpoints := corroboratedEndpoints(devices, owners)
	for i := range devices {
		d := &devices[i]
		reliable := map[string]bool{}
		for _, raw := range d.MACAddresses {
			mac := endpointMAC(raw)
			if mac == "" {
				continue
			}
			if shared[mac] && !d.CurrentLocalHost {
				d.SharedMACAddresses = append(d.SharedMACAddresses, mac)
			} else {
				reliable[mac] = true
			}
		}
		if d.IdentityGroup != "" {
			continue
		}
		if mac := endpoints[i]; mac != "" {
			reliable = map[string]bool{mac: true}
			d.MAC = mac
			d.IdentityWarnings = append(d.IdentityWarnings, "Address grouping is corroborated by an observed MAC matching a modified EUI-64 IPv6 interface identifier; other frame MAC associations remain recorded.")
		}
		if len(reliable) == 1 {
			for mac := range reliable {
				candidates[mac] = append(candidates[mac], i)
			}
		}
		if len(reliable) > 1 {
			d.IdentityWarnings = append(d.IdentityWarnings, "Multiple endpoint MACs were observed at this address. Current device ownership is not established; histories remain separate.")
		}
	}
	for mac, indices := range candidates {
		if len(indices) < 2 {
			continue
		}
		v4, v6 := 0, 0
		for _, i := range indices {
			ip := net.ParseIP(strings.Split(devices[i].DeviceID, "%")[0])
			if ip == nil {
				continue
			}
			if ip.To4() != nil {
				v4++
			} else {
				v6++
			}
		}
		for _, i := range indices {
			if v4 == 1 && v6 > 0 && v4+v6 == len(indices) {
				devices[i].IdentityGroup = mac
			} else {
				devices[i].IdentityWarnings = append(devices[i].IdentityWarnings, "Matching MAC across multiple address histories: possible DHCP reassignment or shared interface; not automatically merged.")
			}
		}
	}
	for i := range devices {
		d := &devices[i]
		if d.IdentityGroup != "" {
			for j := range devices {
				if i != j && devices[j].IdentityGroup == d.IdentityGroup {
					d.RelatedAddresses = append(d.RelatedAddresses, devices[j].DeviceID)
				}
			}
		} else {
			for _, indices := range candidates {
				contains := false
				for _, j := range indices {
					if i == j {
						contains = true
					}
				}
				if contains {
					for _, j := range indices {
						if i != j {
							d.RelatedAddresses = append(d.RelatedAddresses, devices[j].DeviceID)
						}
					}
				}
			}
		}
		sort.Strings(d.RelatedAddresses)
		sort.Strings(d.SharedMACAddresses)
		sort.Strings(d.HistoricalMACAddresses)
	}
}
