package discovery

import (
	"reflect"
	"testing"
)

func TestProductClassificationWithoutCustomerIdentifiers(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		fingerprint                 Fingerprint
		category, group, confidence string
	}{
		{"lgwebostv.local", Fingerprint{}, "Television", "Media & entertainment", "hostname inference"},
		{"XBOX", Fingerprint{}, "Game console", "Media & entertainment", "hostname inference"},
		{"xbox-bedroom.local", Fingerprint{}, "Game console", "Media & entertainment", "hostname inference"},
		{"playstation-123.local", Fingerprint{}, "Game console", "Media & entertainment", "hostname inference"},
		{"roku-living-room.local", Fingerprint{}, "TV streaming device", "Media & entertainment", "hostname inference"},
		{"anything", Fingerprint{Model: "ExampleCo Smart TV 500"}, "Television", "Media & entertainment", "service inference"},
		{"anything", Fingerprint{Model: "ExampleCo IP Camera 900"}, "Network camera", "IoT", "service inference"},
		{"anything", Fingerprint{Model: "ExampleCo Smart Plug 300"}, "Smart outlet", "IoT", "service inference"},
		{"anything", Fingerprint{Model: "Synology DiskStation DS220+"}, "Storage server", "Storage & servers", "service inference"},
		{"anything", Fingerprint{Advertisements: []Advertisement{{Service: "_uscan._tcp.local"}}}, "Scanner", "Printers & scanners", "advertised"},
		{"anything", Fingerprint{Advertisements: []Advertisement{{Service: "_uscan._tcp.local"}, {Service: "_ipp._tcp.local"}}}, "Multifunction printer", "Printers & scanners", "corroborated"},
		{"unhelpful-name.local", Fingerprint{Advertisements: []Advertisement{{Service: "upnp", Name: "lgwebostv.local"}}}, "Television", "Media & entertainment", "hostname inference"},
		{"generic.local", Fingerprint{Services: []Service{{Name: "http", Extra: "LG webOS TV"}}}, "Television", "Media & entertainment", "service inference"},
	} {
		t.Run(tc.name+tc.category, func(t *testing.T) {
			got := Classify(tc.name, tc.fingerprint, nil, "Intel Corporation")
			if got.Category != tc.category || got.Group != tc.group || got.Confidence != tc.confidence || got.Reason == "" || len(got.Evidence) == 0 {
				t.Fatalf("%+v", got)
			}
			if tc.fingerprint.Model == "" && got.Model != "" {
				t.Fatal("model fabricated", got.Model)
			}
			if got.Manufacturer == "Intel Corporation" {
				t.Fatal("NIC manufacturer became product manufacturer")
			}
		})
	}
}

func TestGenericNamesAndPortsDoNotInventCategories(t *testing.T) {
	for _, name := range []string{"chris.local", "pvs.local", "es1-123456789abc.local", "192.168.5.7", "sorreh.local", "not-an-xbox.local", "xboxoffice.local"} {
		got := Classify(name, Fingerprint{}, []int{22, 80, 443, 445, 554, 9100}, "Apple, Inc.")
		if got.Category != "Unknown device" || got.Model != "" {
			t.Fatalf("%s: %+v", name, got)
		}
	}
}

func TestAdvertisedTelevisionNameOutranksGenericMediaCapability(t *testing.T) {
	for _, name := range []string{`50" ExampleBrand Roku TV`, "ExampleBrand Smart TV", "ExampleBrand webOS TV"} {
		f := Fingerprint{DeviceType: "urn:schemas-upnp-org:device:MediaRenderer:1", Advertisements: []Advertisement{{Service: "upnp", Name: name}, {Service: "_airplay._tcp.local"}}}
		got := Classify("generic.local", f, nil, "")
		if got.Category != "Television" || got.Confidence != "hostname inference" {
			t.Fatalf("%s: %+v", name, got)
		}
		if got.Model != "" {
			t.Fatal("invented model")
		}
	}
	got := Classify("pvs.local", Fingerprint{Advertisements: []Advertisement{{Service: "_airplay._tcp.local"}}}, nil, "")
	if got.Category != "AirPlay media device" {
		t.Fatalf("generic capability guessed hardware: %+v", got)
	}
}

func TestIndependentEvidenceHasStablePrecedence(t *testing.T) {
	ads := []Advertisement{{Service: "_airplay._tcp.local"}, {Service: "_device-info._tcp.local", Model: "MacBookPro18,3"}, {Service: "upnp", Name: "Xbox"}}
	a := Classify("lgwebostv.local", Fingerprint{Advertisements: ads}, nil, "")
	b := Classify("lgwebostv.local", Fingerprint{Advertisements: []Advertisement{ads[2], ads[1], ads[0]}}, nil, "")
	if !reflect.DeepEqual(a, b) || a.Category != "Laptop" {
		t.Fatalf("advertisement order changed result: %+v %+v", a, b)
	}
	got := Classify("xbox.local", Fingerprint{DeviceType: "urn:schemas-upnp-org:device:Printer:1"}, nil, "")
	if got.Category != "Printer" {
		t.Fatalf("hostname overrode protocol role: %+v", got)
	}
	got = Classify("xbox.local", Fingerprint{LocalCategory: "Desktop", Model: "OS reported model"}, nil, "")
	if got.Category != "Desktop" || got.Confidence != "local system" {
		t.Fatalf("hostname overrode OS: %+v", got)
	}
}

func TestFingerprintRegistryHasUniqueIDsAndUsefulPatterns(t *testing.T) {
	seen := map[string]bool{}
	for _, rule := range fingerprintRules {
		if rule.ID == "" || seen[rule.ID] || rule.Category == "" || rule.Group == "" || (rule.host == nil && rule.model == nil && rule.service == nil) {
			t.Fatalf("bad registry rule: %+v", rule)
		}
		seen[rule.ID] = true
	}
}
