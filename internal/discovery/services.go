package discovery

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"project-sentinel/internal/cleanup"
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
		defer cleanup.Close(c)
		if err := c.SetReadDeadline(time.Now().Add(300 * time.Millisecond)); err != nil {
			return s
		}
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
	return inspectHTTPService(ctx, ip, port, scheme)
}
func inspectHTTPService(ctx context.Context, ip string, port int, scheme string) *Service {
	s := &Service{Port: port, Protocol: "tcp", Name: "unknown", Method: "observed"}
	address := net.JoinHostPort(ip, strconv.Itoa(port))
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
		// A certificate failure can still expose self-reported subject metadata.
		// Preserve that observation without accepting the certificate or fetching
		// content through an unverified TLS connection.
		var certificateError *tls.CertificateVerificationError
		if errors.As(err, &certificateError) && len(certificateError.UnverifiedCertificates) > 0 {
			s.Name = "https"
			s.Method = "tls-certificate"
			s.Extra = cleanEvidence("Unverified device certificate subject: " + certificateError.UnverifiedCertificates[0].Subject.String())
		}
		return s
	}
	defer cleanup.Close(response.Body)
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
