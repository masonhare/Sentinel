package discovery

import "testing"

func TestClassificationUsesSpecificEvidence(t *testing.T) {
	cases := []struct {
		name                 string
		f                    Fingerprint
		ports                []int
		category, confidence string
	}{
		{"eero-sejn.local", Fingerprint{}, nil, "Mesh Wi-Fi router", "hostname inference"},
		{"android_3crcv48u.local", Fingerprint{}, nil, "Android device", "hostname inference"},
		{"yolink.local", Fingerprint{}, nil, "YoLink smart-home device", "hostname inference"},
		{"HP77D810", Fingerprint{}, []int{631}, "Printer", "corroborated"},
		{"HP77D810", Fingerprint{}, nil, "Unknown device", "unknown"},
		{"unknown", Fingerprint{}, []int{631}, "Unknown device", "unknown"},
		{"ASUS_Zephyrus", Fingerprint{LocalCategory: "Laptop", Model: "ROG Zephyrus G14"}, nil, "Laptop", "local system"},
		{"printer", Fingerprint{Advertisements: []Advertisement{{Service: "ipp", Model: "HP ENVY Photo 6200 series"}}}, nil, "Printer", "advertised"},
		{"mac", Fingerprint{Model: "MacBookPro18,3", Advertisements: []Advertisement{{Service: "_airplay._tcp.local"}}}, nil, "Laptop", "advertised"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Classify(c.name, c.f, c.ports, "Apple, Inc.")
			if got.Category != c.category || got.Confidence != c.confidence {
				t.Fatalf("%+v", got)
			}
			if c.category == "Unknown device" && got.Manufacturer != "" {
				t.Fatal("NIC vendor used as device manufacturer")
			}
		})
	}
}

func TestDeviceGroupsSeparateIoTFromPersonalAndInfrastructure(t *testing.T) {
	cases := []struct {
		name  string
		f     Fingerprint
		group string
	}{
		{"android_phone.local", Fingerprint{}, "Mobile devices"},
		{"eero-main.local", Fingerprint{}, "Network equipment"},
		{"laptop", Fingerprint{LocalCategory: "Laptop"}, "Computers"},
		{"phone", Fingerprint{Model: "iPhone15,2"}, "Mobile devices"},
		{"tablet", Fingerprint{Model: "iPad13,1"}, "Mobile devices"},
		{"printer", Fingerprint{Advertisements: []Advertisement{{Service: "ipp"}}}, "Printers & scanners"},
		{"tv", Fingerprint{Advertisements: []Advertisement{{Service: "_androidtvremote2._tcp.local"}}}, "Media & entertainment"},
		{"light", Fingerprint{DeviceType: "urn:schemas-upnp-org:device:DimmableLight:1"}, "IoT"},
		{"camera", Fingerprint{DeviceType: "urn:schemas-upnp-org:device:DigitalSecurityCamera:1"}, "IoT"},
		{"server", Fingerprint{DeviceType: "urn:schemas-upnp-org:device:MediaServer:1"}, "Storage & servers"},
		{"unknown", Fingerprint{DeviceType: "untrusted-camera-text"}, "Unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Classify(tc.name, tc.f, nil, "Apple")
			if got.Group != tc.group {
				t.Fatalf("%+v", got)
			}
		})
	}
}

func TestHomeKitIoTSubtypesRemainAdvertisedHints(t *testing.T) {
	for hint, want := range map[string]string{"5": "Smart light", "7": "Smart outlet", "9": "Thermostat", "10": "Sensor", "17": "Network camera", "31": "Television", "33": "Router", "999": "Smart-home accessory"} {
		got := Classify("accessory", Fingerprint{Advertisements: []Advertisement{{Service: "_hap._tcp.local", CategoryHint: hint}}}, nil, "")
		if got.Category != want || got.Confidence != "advertised" {
			t.Fatalf("hint %s: %+v", hint, got)
		}
	}
}
