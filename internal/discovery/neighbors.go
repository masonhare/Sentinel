package discovery

import (
	"context"
	"net"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func neighbors(ctx context.Context) map[string]string {
	command, args := "arp", []string{"-a"}
	if runtime.GOOS == "linux" {
		command, args = "ip", []string{"neigh", "show"}
	}
	probe, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	cmd := exec.CommandContext(probe, command, args...)
	hideCommand(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parseNeighbors(string(out))
}
func parseNeighbors(raw string) map[string]string {
	result := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		ip, mac := "", ""
		for _, field := range strings.Fields(line) {
			field = strings.Trim(field, "()")
			if net.ParseIP(field) != nil {
				ip = field
			}
			if h, err := net.ParseMAC(strings.ReplaceAll(field, "-", ":")); err == nil && len(h) == 6 && h[0]&1 == 0 && h.String() != "00:00:00:00:00:00" {
				mac = h.String()
			}
		}
		if ip != "" && mac != "" {
			result[ip] = mac
		}
	}
	return result
}
