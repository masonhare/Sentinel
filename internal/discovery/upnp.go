package discovery

import (
	"bufio"
	"context"
	"encoding/xml"
	"io"
	"net"
	"net/http"
	"net/url"
	"project-sentinel/internal/cleanup"
	"strings"
	"time"
)

// UPnPDevice contains device description information advertised through UPnP.
// Only fetch a description from the responding device itself. Never follow
// redirects or fetch arbitrary URLs supplied by multicast responses.
type UPnPDevice struct {
	DeviceType   string       `xml:"deviceType"`
	Name         string       `xml:"friendlyName"`
	Manufacturer string       `xml:"manufacturer"`
	Model        string       `xml:"modelName"`
	ModelNumber  string       `xml:"modelNumber"`
	Devices      []UPnPDevice `xml:"deviceList>device"`
}

func upnpProfile(ctx context.Context, ip string) UPnPDevice {
	if net.ParseIP(ip).To4() == nil {
		return UPnPDevice{}
	}
	location := ssdpLocation(ctx, ip, net.JoinHostPort(ip, "1900"), 500*time.Millisecond)
	if location == nil && ctx.Err() == nil {
		location = ssdpLocation(ctx, ip, "239.255.255.250:1900", 1200*time.Millisecond)
	}
	if location == nil {
		return UPnPDevice{}
	}
	request, err := http.NewRequestWithContext(ctx, "GET", location.String(), nil)
	if err != nil {
		return UPnPDevice{}
	}
	transport := &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 300 * time.Millisecond}).DialContext, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Timeout: 700 * time.Millisecond, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	result, err := client.Do(request)
	if err != nil {
		return UPnPDevice{}
	}
	defer cleanup.Close(result.Body)
	if result.StatusCode != 200 {
		return UPnPDevice{}
	}
	return decodeUPnPDescription(result.Body)
}
func decodeUPnPDescription(body io.Reader) UPnPDevice {
	var document struct {
		Device UPnPDevice `xml:"device"`
	}
	if xml.NewDecoder(io.LimitReader(body, 65536)).Decode(&document) != nil {
		return UPnPDevice{}
	}
	document.Device = selectDescriptionDevice(document.Device)
	name := strings.TrimSpace(document.Device.Name)
	if len(name) > 100 || strings.ContainsAny(name, "\r\n\x00") {
		return UPnPDevice{}
	}
	document.Device.Name = name
	if number := cleanEvidence(document.Device.ModelNumber); number != "" && !strings.Contains(document.Device.Model, number) {
		document.Device.Model = cleanEvidence(document.Device.Model + " (" + number + ")")
	}
	return document.Device
}

// Descriptions can wrap a useful device profile in a generic root container.
// Prefer a supported advertised role and retain its own associated metadata.
func selectDescriptionDevice(root UPnPDevice) UPnPDevice {
	best := root
	bestScore := -1
	visited := 0
	var visit func(UPnPDevice, int)
	visit = func(d UPnPDevice, depth int) {
		if depth > 8 || visited >= 64 {
			return
		}
		visited++
		score := 0
		if d.Model != "" {
			score += 10
		}
		if d.Name != "" {
			score += 10
		}
		if category, _ := advertisedCategory(d.DeviceType); category != "" {
			score += 40
		}
		if score > bestScore {
			best, bestScore = d, score
		}
		for _, child := range d.Devices {
			visit(child, depth+1)
		}
	}
	visit(root, 0)
	best.Devices = nil
	return best
}

// Use the route to the target to select the sending interface. Multicast replies
// from other devices must never be attributed to the target being fingerprinted.
func ssdpLocation(ctx context.Context, ip, destination string, wait time.Duration) *url.URL {
	route, err := (&net.Dialer{Timeout: 200 * time.Millisecond}).DialContext(ctx, "udp4", net.JoinHostPort(ip, "1900"))
	if err != nil {
		return nil
	}
	local := route.LocalAddr().(*net.UDPAddr).IP
	cleanup.Close(route)
	connection, err := net.ListenUDP("udp4", &net.UDPAddr{IP: local})
	if err != nil {
		return nil
	}
	defer cleanup.Close(connection)
	stop := context.AfterFunc(ctx, func() { cleanup.Close(connection) })
	defer stop()
	deadline := time.Now().Add(wait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := connection.SetDeadline(deadline); err != nil {
		return nil
	}
	target, err := net.ResolveUDPAddr("udp4", destination)
	if err != nil {
		return nil
	}
	request := []byte("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: ssdp:all\r\n\r\n")
	if _, err = connection.WriteToUDP(request, target); err != nil {
		return nil
	}
	buffer := make([]byte, 4096)
	for count := 0; count < 64; count++ {
		n, peer, err := connection.ReadFromUDP(buffer)
		if err != nil {
			return nil
		}
		if !peer.IP.Equal(net.ParseIP(ip)) {
			continue
		}
		location := ssdpResponseLocation(buffer[:n], ip)
		if location != nil {
			return location
		}
	}
	return nil
}
func ssdpResponseLocation(body []byte, ip string) *url.URL {
	response, err := http.ReadResponse(bufio.NewReader(strings.NewReader(string(body))), nil)
	if err != nil {
		return nil
	}
	defer cleanup.Close(response.Body)
	if response.StatusCode != http.StatusOK {
		return nil
	}
	location, err := url.Parse(response.Header.Get("Location"))
	if err != nil || !safeDescriptionURL(location, ip) {
		return nil
	}
	return location
}

func safeDescriptionURL(u *url.URL, ip string) bool {
	return u != nil && u.Scheme == "http" && u.User == nil && net.ParseIP(u.Hostname()) != nil && net.ParseIP(u.Hostname()).Equal(net.ParseIP(ip))
}
