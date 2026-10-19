package httpapi

import (
	"net"
	"sort"
	"strings"
)

// Grouping is a presentation hint, never a rewrite of stored identities or history.
// Broadly shared MACs are likely bridges/proxies and cannot identify an endpoint.
func annotateDeviceAddresses(devices []DeviceResponse) {
	owners := map[string][]int{}
	for i, d := range devices {
		seen := map[string]bool{}
		for _, raw := range d.MACAddresses {
			mac, err := net.ParseMAC(raw)
			if err != nil || len(mac) != 6 || mac[0]&1 != 0 {
				continue
			}
			key := mac.String()
			if !seen[key] {
				owners[key] = append(owners[key], i)
				seen[key] = true
			}
		}
	}
	shared := map[string]bool{}
	for mac, indices := range owners {
		v4 := 0
		for _, i := range indices {
			if ip := net.ParseIP(devices[i].DeviceID); ip != nil && ip.To4() != nil {
				v4++
			}
		}
		shared[mac] = v4 > 2 || len(indices) > 4
	}
	candidates := map[string][]int{}
	for i := range devices {
		reliable := []string{}
		for _, raw := range devices[i].MACAddresses {
			mac, err := net.ParseMAC(raw)
			if err != nil {
				continue
			}
			key := mac.String()
			if shared[key] {
				devices[i].SharedMACAddresses = append(devices[i].SharedMACAddresses, key)
			} else {
				reliable = append(reliable, key)
			}
		}
		if len(reliable) == 1 {
			candidates[reliable[0]] = append(candidates[reliable[0]], i)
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
			for _, j := range indices {
				if i != j {
					devices[i].RelatedAddresses = append(devices[i].RelatedAddresses, devices[j].DeviceID)
				}
			}
			sort.Strings(devices[i].RelatedAddresses)
			// Multiple IPv4 addresses can indicate DHCP reuse or proxying: require review.
			if v4 == 1 && v6 > 0 && v4+v6 == len(indices) {
				devices[i].IdentityGroup = mac
			}
		}
	}
}
