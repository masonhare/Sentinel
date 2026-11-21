package discovery

import (
	"context"
	"encoding/binary"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

func scanScopes(networks []*net.IPNet) ([]string, string) {
	return configuredScopes(networks, strings.TrimSpace(os.Getenv("SENTINEL_DISCOVERY_CIDR")))
}
func configuredScopes(networks []*net.IPNet, explicit string) ([]string, string) {
	scopes := []string{}
	seen := map[string]bool{}
	warning := ""
	for _, network := range networks {
		if network.IP.To4() == nil || !network.IP.IsPrivate() {
			continue
		}
		ones, bits := network.Mask.Size()
		if bits != 32 {
			continue
		}
		n := &net.IPNet{IP: network.IP.Mask(network.Mask), Mask: network.Mask}
		if explicit != "" {
			ip, requested, err := net.ParseCIDR(explicit)
			if err != nil || ip.To4() == nil {
				return nil, "Invalid discovery subnet"
			}
			last := lastAddress(requested)
			if !network.Contains(ip) || !network.Contains(last) {
				continue
			}
			n = requested
			ones, bits = n.Mask.Size()
		}
		if ones < 20 || ones > 30 {
			warning = "Automatic sweep supports on-link IPv4 /20 to /30 subnets; choose a smaller on-link subnet in Device discovery settings"
			continue
		}
		key := n.String()
		if !seen[key] {
			scopes = append(scopes, key)
			seen[key] = true
		}
	}
	if explicit != "" && len(scopes) == 0 {
		return nil, "Requested discovery scope is not within an active local private subnet"
	}
	return scopes, warning
}
func lastAddress(n *net.IPNet) net.IP {
	ip := n.IP.To4()
	if ip == nil {
		return nil
	}
	last := append(net.IP(nil), ip...)
	for i := 0; i < 4; i++ {
		last[i] |= ^n.Mask[i]
	}
	return last
}
func subnetAddresses(scope string) []string {
	_, n, err := net.ParseCIDR(scope)
	if err != nil || n.IP.To4() == nil {
		return nil
	}
	ones, bits := n.Mask.Size()
	if bits != 32 || ones < 20 || ones > 30 {
		return nil
	}
	base := binary.BigEndian.Uint32(n.IP.To4())
	count := uint32(1) << uint32(32-ones)
	result := []string{}
	for i := uint32(1); i < count-1; i++ {
		ip := make(net.IP, 4)
		binary.BigEndian.PutUint32(ip, base+i)
		result = append(result, ip.String())
	}
	return result
}
func nativeSweep(ctx context.Context, scopes []string) []Evidence {
	return nativeSweepWithProgress(ctx, scopes, nil)
}
func nativeSweepWithProgress(ctx context.Context, scopes []string, progress func(int, int)) []Evidence {
	addresses := []string{}
	seen := map[string]bool{}
	for _, scope := range scopes {
		for _, ip := range subnetAddresses(scope) {
			if !seen[ip] {
				seen[ip] = true
				addresses = append(addresses, ip)
			}
		}
	}
	if progress != nil {
		progress(0, len(addresses))
	}
	slots := make(chan struct{}, 32)
	var wg sync.WaitGroup
	var mu sync.Mutex
	found := map[string]Evidence{}
	done := 0
	for _, ip := range addresses {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return evidenceValues(found)
		}
		wg.Add(1)
		go func(address string) {
			defer wg.Done()
			defer func() { <-slots }()
			mac := ""
			if ctx.Err() == nil {
				mac = probeARP(address)
			}
			if mac != "" || ping(ctx, address) {
				mu.Lock()
				found[address] = Evidence{IP: address, MAC: mac, Reachable: true}
				mu.Unlock()
			}
			mu.Lock()
			done++
			if progress != nil {
				progress(done, len(addresses))
			}
			mu.Unlock()
		}(ip)
	}
	wg.Wait()
	networks := localNetworks()
	for ip, mac := range neighbors(ctx) {
		if onLink(ip, networks) {
			if _, ok := found[ip]; ok {
				e := found[ip]
				e.MAC = mac
				found[ip] = e
			}
		}
	}
	return evidenceValues(found)
}
func evidenceValues(found map[string]Evidence) []Evidence {
	result := make([]Evidence, 0, len(found))
	for _, e := range found {
		result = append(result, e)
	}
	return result
}
func ping(ctx context.Context, address string) bool {
	probe, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()
	args := []string{"-c", "1", "-W", "1", address}
	if runtime.GOOS == "windows" {
		args = []string{"-n", "1", "-w", "400", address}
	} else if runtime.GOOS == "darwin" {
		args = []string{"-c", "1", "-W", "400", address}
	}
	cmd := exec.CommandContext(probe, "ping", args...)
	hideCommand(cmd)
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return runtime.GOOS != "windows" || strings.Contains(strings.ToUpper(string(out)), "TTL=")
}
