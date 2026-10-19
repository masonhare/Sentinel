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
