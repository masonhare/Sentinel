package discovery

import (
	"encoding/binary"
	"net"
	"net/url"
	"testing"
)

func TestManufacturerRegistryAndPrivateMAC(t *testing.T) {
	if len(vendors) < 10000 {
		t.Fatalf("invalid registry: %d", len(vendors))
	}
	if Vendor("00:00:0c:00:00:01") == "" {
		t.Fatal("known IEEE prefix missing")
	}
	if Vendor("a2:fd:85:25:eb:cd") != "Private/randomized MAC" {
		t.Fatal("private address attributed to manufacturer")
	}
	if Vendor("ff:ff:ff:ff:ff:ff") != "" || Vendor("broken") != "" {
		t.Fatal("invalid address accepted")
	}
}
func TestLocalScopeAndNeighborParsing(t *testing.T) {
	_, network, _ := net.ParseCIDR("192.168.1.0/24")
	nets := []*net.IPNet{network}
	for _, ip := range []string{"8.8.8.8", "192.168.2.1", "224.0.0.251", "0.0.0.0", "127.0.0.1"} {
		if onLink(ip, nets) {
			t.Fatalf("outside scope: %s", ip)
		}
	}
	if !onLink("192.168.1.55", nets) {
		t.Fatal("local target rejected")
	}
	found := parseNeighbors(" 192.168.1.55  00-00-0c-12-34-56 dynamic\n192.168.1.56 dev eth0 lladdr 00:00:0c:12:34:57 REACHABLE\n224.0.0.251 01-00-5e-00-00-fb static")
	if len(found) != 2 || found["192.168.1.55"] != "00:00:0c:12:34:56" {
		t.Fatalf("bad neighbors: %v", found)
	}
}
func TestUPnPURLCannotRedirectToAnotherHost(t *testing.T) {
	for _, raw := range []string{"http://evil.example/test", "http://192.168.1.56/test", "file:///test", "http://user:pass@192.168.1.55/test"} {
		u, _ := url.Parse(raw)
		if safeDescriptionURL(u, "192.168.1.55") {
			t.Fatal(raw)
		}
	}
	u, _ := url.Parse("http://192.168.1.55:8000/device.xml")
	if !safeDescriptionURL(u, "192.168.1.55") {
		t.Fatal("valid description rejected")
	}
}
func TestPTRMustMatchQuery(t *testing.T) {
	owner := "55.1.168.192.in-addr.arpa"
	data := make([]byte, 12)
	data[2] = 0x84
	data[7] = 1
	for _, s := range []string{"55", "1", "168", "192", "in-addr", "arpa"} {
		data = append(data, byte(len(s)))
		data = append(data, s...)
	}
	data = append(data, 0, 0, 12, 0, 1, 0, 0, 0, 60, 0, 13, 5, 'p', 'h', 'o', 'n', 'e', 5, 'l', 'o', 'c', 'a', 'l', 0)
	if ptrAnswer(data, owner) != "phone.local" || ptrAnswer(data, "other") != "" {
		t.Fatal("incorrect PTR correlation")
	}
	for i := range data {
		ptrAnswer(data[:i], owner)
	}
	binary.BigEndian.PutUint16(data[6:8], 300)
	if ptrAnswer(data, owner) != "" {
		t.Fatal("unbounded answer count")
	}
}
