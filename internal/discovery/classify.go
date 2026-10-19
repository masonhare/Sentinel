package discovery

import (
	"regexp"
	"strings"
)

var hpPrinterName = regexp.MustCompile(`(?i)^hp(?:[0-9a-f]{6}|[0-9a-f]{12})(?:\.local)?$`)
var epsonPrinterName = regexp.MustCompile(`(?i)^epson[0-9a-f]{6}(?:\.local)?$`)

// Classify uses direct protocol evidence first. Network names and service hints
// are qualified separately; a MAC manufacturer alone never determines a type.
func Classify(name string, f Fingerprint, ports []int, vendor string) Classification {
	c := Classification{Category: "Unknown device", Group: "Unknown", Confidence: "unknown", Evidence: []string{}, Model: f.Model, Manufacturer: f.Manufacturer}
	set := func(category, group, confidence, reason string) Classification {
		c.Category, c.Group, c.Confidence = category, group, confidence
		c.Evidence = append(c.Evidence, reason)
		return c
	}
	if f.LocalCategory != "" {
		group := "Computers"
		if f.LocalCategory == "Laptop" {
			group = "Laptops"
		}
		return set(f.LocalCategory, group, "local system", "Device category reported by this computer's operating system/hardware")
	}
	for _, ad := range f.Advertisements {
		if c.Model == "" {
			c.Model = ad.Model
		}
		if c.Manufacturer == "" {
			c.Manufacturer = ad.Manufacturer
		}
	}
	if c.Manufacturer == "" {
		for _, brand := range []string{"HP", "Brother", "Canon", "Epson", "Lexmark", "Xerox", "Ricoh"} {
			if strings.HasPrefix(strings.ToLower(c.Model), strings.ToLower(brand)+" ") {
				c.Manufacturer = brand
				break
			}
		}
	}
	model := strings.ToLower(c.Model)
	switch {
	case strings.HasPrefix(model, "macbook"):
		return set("Laptop", "Laptops", "advertised", "Advertised Apple laptop model identifier")
	case strings.HasPrefix(model, "iphone"):
		return set("Phone", "IoT", "advertised", "Advertised iPhone model identifier")
	case strings.HasPrefix(model, "ipad"):
		return set("Tablet", "IoT", "advertised", "Advertised iPad model identifier")
	case strings.HasPrefix(model, "appletv"):
		return set("Apple TV", "IoT", "advertised", "Advertised Apple TV model identifier")
	}
	for _, ad := range f.Advertisements {
		if c.Model == "" {
			c.Model = ad.Model
		}
		if c.Manufacturer == "" {
			c.Manufacturer = ad.Manufacturer
		}
		switch ad.Service {
		case "ipp", "_ipp._tcp.local", "_ipps._tcp.local", "_printer._tcp.local":
			return set("Printer", "IoT", "advertised", "Printing service advertised by the device")
		case "_androidtvremote2._tcp.local":
			return set("Android TV", "IoT", "advertised", "Android TV remote service advertised by the device")
		case "_googlecast._tcp.local":
			return set("Casting/media device", "IoT", "advertised", "Google Cast service advertised by the device")
		case "_airplay._tcp.local", "_raop._tcp.local":
			return set("AirPlay media device", "IoT", "advertised", "AirPlay/remote audio service advertised by the device")
		case "_hap._tcp.local":
			return set("Smart-home accessory", "IoT", "advertised", "HomeKit accessory protocol advertised by the device")
		}
	}
	hostname := strings.ToLower(strings.TrimSuffix(name, "."))
	switch {
	case strings.HasPrefix(hostname, "eero-") || strings.HasPrefix(hostname, "eero."):
		c.Manufacturer = "eero"
		return set("Mesh Wi-Fi router", "IoT", "hostname inference", "Advertised hostname identifies the eero product family")
	case strings.HasPrefix(hostname, "android") && (hostname == "android" || strings.HasPrefix(hostname, "android-") || strings.HasPrefix(hostname, "android_") || strings.HasPrefix(hostname, "android.")):
		return set("Android device", "IoT", "hostname inference", "Android hostname; phone versus tablet/TV is not established")
	case hostname == "yolink.local" || strings.HasPrefix(hostname, "yolink-"):
		c.Manufacturer = "YoLink"
		return set("YoLink smart-home device", "IoT", "hostname inference", "YoLink hostname; hub model is not established")
	case hpPrinterName.MatchString(hostname) || epsonPrinterName.MatchString(hostname):
		for _, p := range ports {
			if p == 631 || p == 9100 {
				c.Manufacturer = "HP"
				if epsonPrinterName.MatchString(hostname) {
					c.Manufacturer = "Epson"
				}
				return set("Printer", "IoT", "corroborated", "Printer hostname pattern and a responding printing port")
			}
		}
	}
	for _, s := range f.Services {
		text := strings.ToLower(s.Product + " " + s.Extra)
		if strings.Contains(text, "axis") && strings.Contains(text, "camera") {
			return set("Network camera", "IoT", "service inference", "Camera product text in an HTTP service response")
		}
	}
	for _, p := range ports {
		if p == 631 || p == 9100 {
			c.Evidence = append(c.Evidence, "Printing port responds, but device category is unconfirmed")
			break
		}
	}
	if vendor != "" && vendor != "Private/randomized MAC" {
		c.Evidence = append(c.Evidence, "Network-interface manufacturer: "+vendor+"; this does not identify a product model")
	}
	if c.Model != "" {
		c.Evidence = append(c.Evidence, "Device advertises model: "+c.Model)
	}
	return c
}
