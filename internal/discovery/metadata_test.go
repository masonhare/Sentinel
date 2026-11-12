package discovery

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func TestNestedDescriptionKeepsProductAndRoleTogether(t *testing.T) {
	d := decodeUPnPDescription(strings.NewReader(`<root><device><deviceType>urn:vendor:device:Container:1</deviceType><friendlyName>Generic container</friendlyName><deviceList><device><deviceType>urn:schemas-upnp-org:device:Printer:1</deviceType><friendlyName>Office printer</friendlyName><manufacturer>ExampleCo</manufacturer><modelName>Example Printer</modelName><modelNumber>XL-200</modelNumber></device></deviceList></device></root>`))
	if d.Name != "Office printer" || d.Model != "Example Printer (XL-200)" || d.Manufacturer != "ExampleCo" {
		t.Fatalf("nested profile lost: %+v", d)
	}
	c := Classify(d.Name, Fingerprint{DeviceType: d.DeviceType, Model: d.Model}, nil, "")
	if c.Category != "Printer" {
		t.Fatal(c)
	}
}

func TestSelfSignedCertificateExposesClueWithoutAcceptingTLSOrFetchingContent(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Write([]byte("private device content"))
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	ip, rawPort, _ := net.SplitHostPort(u.Host)
	port, _ := strconv.Atoi(rawPort)
	service := inspectHTTPService(context.Background(), ip, port, "https")
	if service.Method != "tls-certificate" || !strings.HasPrefix(service.Extra, "Unverified device certificate subject:") {
		t.Fatalf("missing qualified certificate clue: %+v", service)
	}
	if requests.Load() != 0 {
		t.Fatal("fetched HTTP content despite failed certificate validation")
	}
	if got := Classify("generic", Fingerprint{Services: []Service{*service}}, nil, ""); got.Category != "Unknown device" {
		t.Fatalf("generic certificate invented type: %+v", got)
	}
}

func TestPartialAdvertisementsDoNotEraseIndependentServices(t *testing.T) {
	previous := []Advertisement{{Service: "_device-info._tcp.local", Model: "MacBookPro18,3"}, {Service: "_airplay._tcp.local"}}
	current := []Advertisement{{Service: "_airplay._tcp.local"}}
	merged := MergeAdvertisements(previous, current)
	if len(merged) != 2 || Classify("generic", Fingerprint{Advertisements: merged}, nil, "").Category != "Laptop" {
		t.Fatalf("lost richer evidence: %+v", merged)
	}
	if len(previous) != 2 || previous[0].Model != "MacBookPro18,3" {
		t.Fatal("mutated caller metadata")
	}
	many := []Advertisement{}
	for i := 0; i < 100; i++ {
		many = append(many, Advertisement{Service: strings.Repeat("s", i+1)})
	}
	if len(MergeAdvertisements(many, nil)) != 64 {
		t.Fatal("unbounded metadata")
	}
}
