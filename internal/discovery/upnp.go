package discovery

import (
	"bufio"
	"context"
	"encoding/xml"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Only fetch a description from the responding device itself. Never follow
// redirects or fetch arbitrary URLs supplied by multicast responses.
type UPnPDevice struct {
	DeviceType   string `xml:"deviceType"`
	Name         string `xml:"friendlyName"`
	Manufacturer string `xml:"manufacturer"`
	Model        string `xml:"modelName"`
}

func upnpProfile(ctx context.Context, ip string) UPnPDevice {
	c, err := net.DialTimeout("udp4", net.JoinHostPort(ip, "1900"), 200*time.Millisecond)
	if err != nil {
		return UPnPDevice{}
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(500 * time.Millisecond))
	_, err = c.Write([]byte("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: upnp:rootdevice\r\n\r\n"))
	if err != nil {
		return UPnPDevice{}
	}
	buf := make([]byte, 4096)
	n, err := c.Read(buf)
	if err != nil {
		return UPnPDevice{}
	}
	response, err := http.ReadResponse(bufio.NewReader(strings.NewReader(string(buf[:n]))), nil)
	if err != nil {
		return UPnPDevice{}
	}
	defer response.Body.Close()
	location, err := url.Parse(response.Header.Get("Location"))
	if err != nil || !safeDescriptionURL(location, ip) {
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
	defer result.Body.Close()
	if result.StatusCode != 200 {
		return UPnPDevice{}
	}
	var document struct {
		Device UPnPDevice `xml:"device"`
	}
	if xml.NewDecoder(io.LimitReader(result.Body, 65536)).Decode(&document) != nil {
		return UPnPDevice{}
	}
	name := strings.TrimSpace(document.Device.Name)
	if len(name) > 100 || strings.ContainsAny(name, "\r\n\x00") {
		return UPnPDevice{}
	}
	document.Device.Name = name
	return document.Device
}
func safeDescriptionURL(u *url.URL, ip string) bool {
	return u != nil && u.Scheme == "http" && u.User == nil && net.ParseIP(u.Hostname()) != nil && net.ParseIP(u.Hostname()).Equal(net.ParseIP(ip))
}
