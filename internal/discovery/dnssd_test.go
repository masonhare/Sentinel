package discovery

import (
	"encoding/binary"
	"testing"
)

func encodeDNSName(name string) []byte {
	var result []byte
	start := 0
	for i := 0; i <= len(name); i++ {
		if i == len(name) || name[i] == '.' {
			part := name[start:i]
			result = append(result, byte(len(part)))
			result = append(result, part...)
			start = i + 1
		}
	}
	return append(result, 0)
}
func serviceResponse(address [4]byte) []byte {
	return serviceResponseTXT(address, "_ipp._tcp.local", "ty=HP ENVY Photo 6200 series")
}
func serviceResponseTXT(address [4]byte, service, txt string) []byte {
	body := make([]byte, 12)
	body[2] = 0x84
	body[7] = 4
	record := func(owner string, kind uint16, value []byte) {
		body = append(body, encodeDNSName(owner)...)
		header := make([]byte, 10)
		binary.BigEndian.PutUint16(header, kind)
		binary.BigEndian.PutUint16(header[2:], 1)
		binary.BigEndian.PutUint32(header[4:], 120)
		binary.BigEndian.PutUint16(header[8:], uint16(len(value)))
		body = append(body, header...)
		body = append(body, value...)
	}
	record(service, 12, encodeDNSName("Printer."+service))
	srv := []byte{0, 0, 0, 0, 2, 119}
	srv = append(srv, encodeDNSName("printer.local")...)
	record("Printer."+service, 33, srv)
	record("Printer."+service, 16, append([]byte{byte(len(txt))}, txt...))
	record("printer.local", 1, address[:])
	return body
}
func TestServiceTXTRequiresDeviceAssociation(t *testing.T) {
	body := serviceResponse([4]byte{192, 168, 1, 55})
	ads := parseServiceAdvertisements(body, "192.168.1.55", "")
	if len(ads) != 1 || ads[0].Model != "HP ENVY Photo 6200 series" || ads[0].Service != "_ipp._tcp.local" {
		t.Fatalf("%+v", ads)
	}
	if len(parseServiceAdvertisements(body, "192.168.1.56", "")) != 0 {
		t.Fatal("unrelated device service accepted")
	}
	for i := range body {
		if len(parseServiceAdvertisements(body[:i], "192.168.1.55", "")) != 0 {
			t.Fatalf("truncated record accepted at %d", i)
		}
	}
}

func TestScannerServiceTXTUsesSameEndpointBindingChecks(t *testing.T) {
	for _, service := range []string{"_scanner._tcp.local", "_uscan._tcp.local", "_uscans._tcp.local", "_pdl-datastream._tcp.local"} {
		body := serviceResponseTXT([4]byte{10, 42, 7, 18}, service, "ty=ExampleCo scan device")
		ads := parseServiceAdvertisements(body, "10.42.7.18", "")
		if len(ads) != 1 || ads[0].Service != service {
			t.Fatalf("%s: %+v", service, ads)
		}
		if len(parseServiceAdvertisements(body, "10.42.7.19", "")) != 0 {
			t.Fatal("unrelated endpoint accepted")
		}
	}
}

func TestHomeKitCategoryHintRequiresAssociatedHomeKitService(t *testing.T) {
	for _, service := range []string{"_hap._tcp.local", "_ipp._tcp.local"} {
		ads := parseServiceAdvertisements(serviceResponseTXT([4]byte{192, 168, 1, 55}, service, "ci=10"), "192.168.1.55", "")
		if len(ads) != 1 {
			t.Fatalf("no associated advertisement: %+v", ads)
		}
		want := ""
		if service == "_hap._tcp.local" {
			want = "10"
		}
		if ads[0].CategoryHint != want {
			t.Fatalf("wrong hint from %s: %+v", service, ads)
		}
	}
}
