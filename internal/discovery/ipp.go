package discovery

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"project-sentinel/internal/cleanup"
	"strconv"
	"time"
)

// Get-Printer-Attributes (0x000b) reads metadata only. No job/document operation
// or raw printing-port payload is sent.
func printerAttributes(ctx context.Context, ip string, port int) map[string]string {
	address := net.JoinHostPort(ip, strconv.Itoa(port))
	transport := &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 250 * time.Millisecond}).DialContext, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 600 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, path := range []string{"/ipp/print", "/ipp/printer", "/"} {
		if ctx.Err() != nil {
			return nil
		}
		request, err := http.NewRequestWithContext(ctx, "POST", "http://"+address+path, bytes.NewReader(ippRequest("ipp://"+address+path)))
		if err != nil {
			return nil
		}
		request.Header.Set("Content-Type", "application/ipp")
		response, err := client.Do(request)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(response.Body, 65536))
		cleanup.Close(response.Body)
		if response.StatusCode == 200 {
			if values := parseIPP(body); len(values) > 0 {
				return values
			}
		}
	}
	return nil
}
func ippRequest(uri string) []byte {
	body := []byte{1, 1, 0, 11, 0, 0, 0, 1, 1}
	appendAttribute := func(tag byte, name, value string) {
		body = append(body, tag, byte(len(name)>>8), byte(len(name)))
		body = append(body, name...)
		body = append(body, byte(len(value)>>8), byte(len(value)))
		body = append(body, value...)
	}
	appendAttribute(0x47, "attributes-charset", "utf-8")
	appendAttribute(0x48, "attributes-natural-language", "en")
	appendAttribute(0x45, "printer-uri", uri)
	for i, name := range []string{"printer-name", "printer-make-and-model", "printer-info", "printer-device-id"} {
		key := ""
		if i == 0 {
			key = "requested-attributes"
		}
		appendAttribute(0x44, key, name)
	}
	return append(body, 3)
}
func parseIPP(body []byte) map[string]string {
	if len(body) < 9 || (body[0] != 1 && body[0] != 2) || binary.BigEndian.Uint16(body[2:4]) > 0x00ff || binary.BigEndian.Uint32(body[4:8]) != 1 {
		return nil
	}
	values := map[string]string{}
	pos := 8
	name := ""
	for count := 0; pos < len(body) && count < 256; count++ {
		tag := body[pos]
		pos++
		if tag == 3 {
			return values
		}
		if tag < 0x10 {
			name = ""
			continue
		}
		if pos+2 > len(body) {
			return nil
		}
		n := int(binary.BigEndian.Uint16(body[pos : pos+2]))
		pos += 2
		if pos+n+2 > len(body) {
			return nil
		}
		if n > 0 {
			name = string(body[pos : pos+n])
		}
		pos += n
		size := int(binary.BigEndian.Uint16(body[pos : pos+2]))
		pos += 2
		if pos+size > len(body) {
			return nil
		}
		if tag == 0x41 || tag == 0x42 || tag == 0x44 {
			switch name {
			case "printer-name", "printer-make-and-model", "printer-info", "printer-device-id":
				values[name] = cleanEvidence(string(body[pos : pos+size]))
			}
		}
		pos += size
	}
	return nil
}
