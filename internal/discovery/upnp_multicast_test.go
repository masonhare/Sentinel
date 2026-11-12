package discovery

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestSSDPResponseRequiresSuccessAndSameDeviceLocation(t *testing.T) {
	for _, test := range []struct {
		status, location string
		valid            bool
	}{
		{"200 OK", "http://10.21.4.5:8000/device.xml", true},
		{"404 Not Found", "http://10.21.4.5/device.xml", false},
		{"200 OK", "http://10.21.4.6/device.xml", false},
		{"200 OK", "http://unrelated.example/device.xml", false},
	} {
		body := []byte("HTTP/1.1 " + test.status + "\r\nLOCATION: " + test.location + "\r\n\r\n")
		if got := ssdpResponseLocation(body, "10.21.4.5") != nil; got != test.valid {
			t.Fatalf("accepted=%v for %+v", got, test)
		}
	}
}

func TestSSDPQueryReadsAdvertisedDescriptionLocation(t *testing.T) {
	receiver, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	receiver.SetDeadline(time.Now().Add(time.Second))
	done := make(chan string, 1)
	go func() {
		buf := make([]byte, 4096)
		n, peer, err := receiver.ReadFromUDP(buf)
		if err != nil {
			done <- ""
			return
		}
		receiver.WriteToUDP([]byte("HTTP/1.1 200 OK\r\nLOCATION: http://127.0.0.1:8081/device.xml\r\n\r\n"), peer)
		done <- string(buf[:n])
	}()
	location := ssdpLocation(context.Background(), "127.0.0.1", receiver.LocalAddr().String(), time.Second)
	if location == nil || location.String() != "http://127.0.0.1:8081/device.xml" {
		t.Fatalf("missing location: %v", location)
	}
	if request := <-done; !strings.Contains(request, "ST: ssdp:all") {
		t.Fatalf("missing advertised service search: %s", request)
	}
}
