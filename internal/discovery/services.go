package discovery

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var titlePattern = regexp.MustCompile(`(?is)<title[^>]*>([^<]{1,200})</title>`)

func cleanEvidence(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 200 {
		value = value[:200]
	}
	return strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, value)
}
func inspectService(ctx context.Context, ip string, port int) *Service {
	s := &Service{Port: port, Protocol: "tcp", Name: "unknown", Method: "observed"}
	address := net.JoinHostPort(ip, strconv.Itoa(port))
	if port == 22 {
		c, err := (&net.Dialer{Timeout: 300 * time.Millisecond}).DialContext(ctx, "tcp", address)
		if err != nil {
			return s
		}
		defer c.Close()
		c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		banner, _ := bufio.NewReader(io.LimitReader(c, 1024)).ReadString('\n')
		if strings.HasPrefix(banner, "SSH-") {
			s.Name = "ssh"
			s.Product = cleanEvidence(banner)
		}
		return s
	}
	if port != 80 && port != 443 && port != 8080 && port != 8443 && port != 8008 {
		return s
	}
	scheme := "http"
	if port == 443 || port == 8443 {
		scheme = "https"
	}
	// Certificate validation is retained. Self-signed HTTPS endpoints still appear
	// as open ports; they are not used for unauthenticated HTTP product claims.
	transport := &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 300 * time.Millisecond}).DialContext, DisableKeepAlives: true, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 500 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequestWithContext(ctx, "GET", scheme+"://"+address+"/", nil)
	if err != nil {
		return s
	}
	response, err := client.Do(request)
	if err != nil {
		return s
	}
	defer response.Body.Close()
	s.Name = scheme
	s.Product = cleanEvidence(response.Header.Get("Server"))
	body, _ := io.ReadAll(io.LimitReader(response.Body, 32768))
	if match := titlePattern.FindSubmatch(body); len(match) > 1 {
		s.Extra = cleanEvidence(string(match[1]))
	}
	if s.Product == "" {
		s.Extra = fmt.Sprintf("HTTP %d %s", response.StatusCode, s.Extra)
	}
	return s
}
