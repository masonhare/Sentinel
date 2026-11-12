package discovery

import (
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"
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

func TestServiceRecordsCanArriveInSeparateMessages(t *testing.T) {
	body := serviceResponseTXT([4]byte{10, 41, 8, 19}, "_smb._tcp.local", "model=ExampleCo Storage Appliance")
	messages := [][]byte{}
	pos := 12
	for i := 0; i < 4; i++ {
		start := pos
		_, next, ok := dnsLabel(body, pos)
		if !ok {
			t.Fatal("fixture")
		}
		pos = next + 10 + int(binary.BigEndian.Uint16(body[next+8:]))
		packet := make([]byte, 12)
		packet[2] = 0x84
		packet[7] = 1
		packet = append(packet, body[start:pos]...)
		messages = append(messages, packet)
	}
	ads := parseServiceMessages([][]byte{messages[2], messages[0], messages[3], messages[1]}, "10.41.8.19", "")
	if len(ads) != 1 || ads[0].Model != "ExampleCo Storage Appliance" || ads[0].Name != "printer" {
		t.Fatalf("split responses lost metadata: %+v", ads)
	}
	if len(parseServiceMessages(messages, "10.41.8.20", "")) != 0 {
		t.Fatal("unrelated endpoint accepted")
	}
	got := Classify("generic.local", Fingerprint{Advertisements: ads}, nil, "")
	if got.Category != "File-sharing server" || got.Group != "Storage & servers" {
		t.Fatalf("advertised role lost: %+v", got)
	}
}

func TestServiceReaderRejectsDifferentSender(t *testing.T) {
	receiver, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	sender, err := net.DialUDP("udp4", nil, receiver.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	sender.Write(serviceResponse([4]byte{10, 41, 8, 19}))
	receiver.SetReadDeadline(time.Now().Add(30 * time.Millisecond))
	if got := readServiceAdvertisements(receiver, "10.41.8.19", ""); len(got) != 0 {
		t.Fatalf("accepted other sender: %+v", got)
	}
}

func TestCanceledServiceQueryReturnsPromptly(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	if got := queryServices(ctx, "127.0.0.1", "", true); len(got) != 0 {
		t.Fatal(got)
	}
	if time.Since(started) > time.Second {
		t.Fatal("canceled query blocked")
	}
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
