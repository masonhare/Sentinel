package discovery

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func ippResponse() []byte {
	data := []byte{1, 1, 0, 0, 0, 0, 0, 1, 4}
	name, value := "printer-make-and-model", "HP ENVY Photo 6200 series"
	data = append(data, 0x41, 0, byte(len(name)))
	data = append(data, name...)
	data = append(data, 0, byte(len(value)))
	data = append(data, value...)
	return append(data, 3)
}
func TestPrinterQueryIsMetadataOnly(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		body, _ := io.ReadAll(r.Body)
		if r.Method != "POST" || r.Header.Get("Content-Type") != "application/ipp" || len(body) < 8 || binary.BigEndian.Uint16(body[2:4]) != 11 {
			t.Error("not Get-Printer-Attributes")
		}
		w.Header().Set("Content-Type", "application/ipp")
		w.Write(ippResponse())
	}))
	defer server.Close()
	host, portString, _ := net.SplitHostPort(server.Listener.Addr().String())
	port, _ := strconv.Atoi(portString)
	values := printerAttributes(context.Background(), host, port)
	if values["printer-make-and-model"] != "HP ENVY Photo 6200 series" || requests != 1 {
		t.Fatalf("%v requests %d", values, requests)
	}
}
func TestMalformedIPPRejected(t *testing.T) {
	body := ippResponse()
	for i := range body {
		if parseIPP(body[:i]) != nil {
			t.Fatalf("truncation at %d accepted", i)
		}
	}
	body[2] = 4
	if parseIPP(body) != nil {
		t.Fatal("IPP error status accepted")
	}
}
