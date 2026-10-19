package httpapi

import "testing"

func TestAddressGroupsIgnoreBridgeMACAndKeepAmbiguity(t *testing.T) {
	const bridge = "3c:5c:f1:b2:d1:73"
	const laptop = "b4:8c:9d:02:23:c7"
	devices := []DeviceResponse{
		{DeviceID: "192.168.4.20", MACAddresses: []string{laptop}},
		{DeviceID: "fe80::20", MACAddresses: []string{laptop}},
		{DeviceID: "192.168.4.25", MACAddresses: []string{"a2:fd:85:25:eb:cd", bridge}},
		{DeviceID: "fe80::25", MACAddresses: []string{"a2:fd:85:25:eb:cd", bridge}},
		{DeviceID: "192.168.4.27", MACAddresses: []string{"80:ce:62:77:d8:10", bridge}},
		{DeviceID: "192.168.4.28", MACAddresses: []string{bridge}},
		{DeviceID: "192.168.4.32", MACAddresses: []string{"70:f7:54:e6:f1:13", bridge}},
		{DeviceID: "192.168.4.59", MACAddresses: []string{"70:f7:54:e6:f1:13"}},
	}
	annotateDeviceAddresses(devices)
	if devices[0].IdentityGroup != laptop || devices[1].IdentityGroup != laptop {
		t.Fatal("laptop address pair not grouped", devices)
	}
	if devices[2].IdentityGroup == "" || devices[2].IdentityGroup != devices[3].IdentityGroup {
		t.Fatal("endpoint MAC not isolated from bridge")
	}
	if devices[4].IdentityGroup != "" || devices[5].IdentityGroup != "" {
		t.Fatal("bridge incorrectly merged devices")
	}
	if devices[6].IdentityGroup != "" || devices[7].IdentityGroup != "" || len(devices[6].RelatedAddresses) != 1 {
		t.Fatal("conflicting IPv4 addresses must require review")
	}
	if len(devices[2].SharedMACAddresses) != 1 {
		t.Fatal("shared bridge evidence hidden")
	}
}

func TestMatchingNamesDoNotGroupDevices(t *testing.T) {
	devices := []DeviceResponse{{DeviceID: "192.168.4.1", Name: "same.local", MACAddresses: []string{"00:11:22:33:44:55"}}, {DeviceID: "fe80::1", Name: "same.local", MACAddresses: []string{"00:11:22:33:44:66"}}}
	annotateDeviceAddresses(devices)
	for _, d := range devices {
		if d.IdentityGroup != "" || len(d.RelatedAddresses) > 0 {
			t.Fatal("name was used as identity proof")
		}
	}
}
