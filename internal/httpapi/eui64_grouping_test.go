package httpapi

import (
	"fmt"
	"math/rand"
	"net"
	"testing"
)

func interfaceAddress(prefix, mac string) string {
	ip := net.ParseIP(prefix).To16()
	m, _ := net.ParseMAC(mac)
	copy(ip[8:], []byte{m[0] ^ 2, m[1], m[2], 0xff, 0xfe, m[3], m[4], m[5]})
	return ip.String()
}

func TestCorroboratedPairsWorkAcrossNetworksWithMixedFrameMACs(t *testing.T) {
	rng := rand.New(rand.NewSource(4291))
	for n := 0; n < 60; n++ {
		mac := func() string {
			b := make([]byte, 6)
			rng.Read(b)
			b[0] &= 0xfe
			return net.HardwareAddr(b).String()
		}
		a, b, bridge := mac(), mac(), mac()
		prefix := []string{"fe80::", "fd31:ba12:2::", "2001:db8:17::"}[n%3]
		v4 := []string{"10.28", "172.22", "192.168"}[n%3]
		rows := []DeviceResponse{
			{DeviceID: fmt.Sprintf("%s.%d.1", v4, n), MACAddresses: []string{a, bridge}},
			{DeviceID: interfaceAddress(prefix, a), MACAddresses: []string{a}},
			{DeviceID: fmt.Sprintf("%s.%d.27", v4, n), MACAddresses: []string{b, bridge}},
			{DeviceID: interfaceAddress(prefix, b), MACAddresses: []string{b, bridge}},
			{DeviceID: fmt.Sprintf("%s.%d.42", v4, n), MACAddresses: []string{bridge}},
		}
		annotateDeviceAddresses(rows)
		if rows[0].IdentityGroup != a || rows[1].IdentityGroup != a || rows[2].IdentityGroup != b || rows[3].IdentityGroup != b || rows[4].IdentityGroup != "" {
			t.Fatalf("network %d: wrong groups: %+v", n, rows)
		}
		for _, i := range []int{0, 1, 2, 3} {
			if len(rows[i].RelatedAddresses) != 1 {
				t.Fatalf("network %d: missing paired address: %+v", n, rows[i])
			}
		}
		if len(rows[0].MACAddresses) != 2 {
			t.Fatal("frame evidence discarded")
		}
	}
}

func TestCorroborationDoesNotOverrideSharedIPv4OrMissingMACProof(t *testing.T) {
	const endpoint = "02:12:34:56:78:90"
	const bridge = "02:aa:bb:cc:dd:ee"
	for _, conflict := range []bool{false, true} {
		rows := []DeviceResponse{
			{DeviceID: "10.47.2.1", Name: "same.local", MACAddresses: []string{endpoint, bridge}},
			{DeviceID: "10.47.2.2", Name: "same.local", MACAddresses: []string{endpoint, bridge}},
			{DeviceID: interfaceAddress("fe80::", endpoint), Name: "same.local", MACAddresses: []string{bridge}},
		}
		if conflict {
			rows[2].MACAddresses = append(rows[2].MACAddresses, endpoint)
		}
		annotateDeviceAddresses(rows)
		for _, row := range rows {
			if row.IdentityGroup != "" {
				t.Fatalf("ambiguous identities merged: %+v", rows)
			}
		}
	}
}

func TestModifiedEUI64AddressRequiresCorrectStructure(t *testing.T) {
	for _, address := range []string{"192.168.1.1", "fe80::1234", "ff02::12:34ff:fe56:7890", "::", "invalid"} {
		if got := ipv6EndpointMAC(address); got != "" {
			t.Fatalf("%s produced MAC %s", address, got)
		}
	}
	if got := ipv6EndpointMAC("fe80::12:34ff:fe56:7890%12"); got != "02:12:34:56:78:90" {
		t.Fatal(got)
	}
}
