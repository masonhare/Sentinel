package httpapi

import (
	"project-sentinel/internal/discovery"
	"testing"
)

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

func TestCurrentHostInterfacesGroupAcrossDifferentMACs(t *testing.T) {
	// Arbitrary names, subnets and MACs: ownership comes only from OS assignments.
	for _, subnet := range []string{"10.42.7.", "192.168.17."} {
		rows := []DeviceResponse{
			{DeviceID: subnet + "8", MACAddresses: []string{"aa:10:20:30:40:50"}},
			{DeviceID: "fe80::1234", MACAddresses: []string{"02:99:88:77:66:55"}},
			{DeviceID: subnet + "9", Name: "same-hostname", MACAddresses: []string{"02:99:88:77:66:55"}},
		}
		local := map[string]discovery.LocalInterface{
			subnet + "8": {MAC: "aa:10:20:30:40:50", Name: "same-hostname"},
			"fe80::1234": {MAC: "02:99:88:77:66:55", Name: "same-hostname"},
		}
		annotateDeviceAddresses(rows, local)
		if rows[0].IdentityGroup == "" || rows[0].IdentityGroup != rows[1].IdentityGroup || len(rows[0].RelatedAddresses) != 1 {
			t.Fatalf("OS-owned adapters split: %+v", rows)
		}
		if rows[2].IdentityGroup == rows[0].IdentityGroup || rows[2].CurrentLocalHost {
			t.Fatal("frame MAC or hostname incorrectly established local ownership")
		}
		if rows[0].MAC == rows[1].MAC {
			t.Fatal("grouping must retain separate interface MACs")
		}
	}
}

func TestLocalDHCPHistoryGroupsWithoutTurningLaptopIntoProxy(t *testing.T) {
	const localMAC = "b4:8c:9d:02:23:c7"
	const oldMAC = "54:bf:64:5b:f0:bc"
	localProfile := func(ip string, macs []string) DeviceResponse {
		return DeviceResponse{DeviceID: ip, Name: "test-laptop", NameSource: "local-host", MACAddresses: macs, Fingerprint: &discovery.Fingerprint{Engine: "native", LocalCategory: "Laptop", Model: "Reported test model"}, Identification: &discovery.Classification{Category: "Laptop", Confidence: "local system"}}
	}
	devices := []DeviceResponse{
		localProfile("192.168.4.20", []string{localMAC}),
		localProfile("fe80::20", []string{localMAC}),
		localProfile("192.168.4.35", []string{oldMAC, localMAC}),
		{DeviceID: "192.168.4.24", MACAddresses: []string{"88:03:55:48:8b:f4", localMAC}},
		{DeviceID: "192.168.4.33", MACAddresses: []string{oldMAC}},
		{DeviceID: "fe80::old", MACAddresses: []string{oldMAC}},
	}
	current := map[string]discovery.LocalInterface{"192.168.4.35": {MAC: localMAC, Name: "test-laptop"}, "fe80::20": {MAC: localMAC, Name: "test-laptop"}}
	annotateDeviceAddresses(devices, current)
	for _, i := range []int{0, 1, 2} {
		if devices[i].IdentityGroup != "local:"+localMAC || len(devices[i].SharedMACAddresses) > 0 {
			t.Fatal("laptop history misclassified", devices[i])
		}
	}
	if !devices[2].CurrentLocalHost || devices[2].MAC != localMAC || len(devices[2].MACAddresses) != 1 || len(devices[2].HistoricalMACAddresses) != 1 || devices[2].HistoricalMACAddresses[0] != oldMAC {
		t.Fatal("current and historical MACs mixed", devices[2])
	}
	if devices[0].CurrentLocalHost || devices[0].Identification.Confidence != "historical local system" {
		t.Fatal("old address presented as current")
	}
	if devices[3].IdentityGroup == devices[2].IdentityGroup || devices[4].IdentityGroup == devices[2].IdentityGroup {
		t.Fatal("incidental old MAC merged unrelated history")
	}
}

func TestManyIPv6AddressesDoNotProveProxy(t *testing.T) {
	rows := []DeviceResponse{{DeviceID: "192.168.1.10", MACAddresses: []string{"00:11:22:33:44:55"}}}
	for _, ip := range []string{"fe80::1", "fe80::2", "fe80::3", "fe80::4", "fe80::5"} {
		rows = append(rows, DeviceResponse{DeviceID: ip, MACAddresses: []string{"00:11:22:33:44:55"}})
	}
	annotateDeviceAddresses(rows)
	for _, row := range rows {
		if len(row.SharedMACAddresses) > 0 || row.IdentityGroup == "" {
			t.Fatal("privacy addresses incorrectly treated as proxy", row)
		}
	}
}
