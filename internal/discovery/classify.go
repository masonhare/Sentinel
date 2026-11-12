package discovery

import (
	"regexp"
	"strings"
)

var hpPrinterName = regexp.MustCompile(`(?i)^hp(?:[0-9a-f]{6}|[0-9a-f]{12})(?:\.local)?$`)
var epsonPrinterName = regexp.MustCompile(`(?i)^epson[0-9a-f]{6}(?:\.local)?$`)

// Classify uses direct protocol evidence first. Network names and service hints
// are qualified separately; a MAC manufacturer alone never determines a type.
func classifySignal(name string, f Fingerprint, ports []int, vendor string) Classification {
	c := Classification{Category: "Unknown device", Group: "Unknown", Confidence: "unknown", Evidence: []string{}, Model: f.Model, Manufacturer: f.Manufacturer}
	set := func(category, group, confidence, reason string) Classification {
		c.Category, c.Group, c.Confidence = category, categoryGroup(category, group), confidence
		c.Reason = reason
		c.Evidence = append(c.Evidence, reason)
		return c
	}
	if f.LocalCategory != "" {
		group := "Computers"
		if f.LocalCategory == "Laptop" {
			group = "Computers"
		}
		return set(f.LocalCategory, group, "local system", "Device category reported by this computer's operating system/hardware")
	}
	// UPnP device types are advertised roles, not guesses from the NIC vendor.
	if category, group := advertisedCategory(f.DeviceType); category != "" {
		return set(category, group, "advertised", "UPnP device description advertises role: "+f.DeviceType)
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
		return set("Laptop", "Computers", "advertised", "Advertised Apple laptop model identifier")
	case strings.HasPrefix(model, "imac"), strings.HasPrefix(model, "macmini"), strings.HasPrefix(model, "macpro"), strings.HasPrefix(model, "macstudio"):
		return set("Desktop", "Computers", "advertised", "Advertised Apple desktop model identifier")
	case strings.HasPrefix(model, "iphone"):
		return set("Phone", "Mobile devices", "advertised", "Advertised iPhone model identifier")
	case strings.HasPrefix(model, "ipad"):
		return set("Tablet", "Mobile devices", "advertised", "Advertised iPad model identifier")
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
		case "_smb._tcp.local", "_afpovertcp._tcp.local":
			return set("File-sharing server", "Storage & servers", "advertised", "File-sharing service advertised by the device; computer versus dedicated storage hardware is not established")
		case "_workstation._tcp.local":
			return set("Computer", "Computers", "advertised", "Workstation role advertised by the device; exact hardware type is not established")
		case "ipp", "_ipp._tcp.local", "_ipps._tcp.local", "_printer._tcp.local", "_pdl-datastream._tcp.local":
			return set("Printer", "Printers & scanners", "advertised", "Printing service advertised by the device")
		case "_scanner._tcp.local", "_uscan._tcp.local", "_uscans._tcp.local":
			return set("Scanner", "Printers & scanners", "advertised", "Scanning service advertised by the device")
		case "_androidtvremote2._tcp.local":
			return set("Android TV", "IoT", "advertised", "Android TV remote service advertised by the device")
		case "_googlecast._tcp.local":
			return set("Casting/media device", "IoT", "advertised", "Google Cast service advertised by the device")
		case "_airplay._tcp.local", "_raop._tcp.local":
			return set("AirPlay media device", "IoT", "advertised", "AirPlay/remote audio service advertised by the device")
		case "_hap._tcp.local":
			if category, group := homeKitCategory(ad.CategoryHint); category != "" {
				return set(category, group, "advertised", "HomeKit advertisement category hint (not an independently verified product model): "+ad.CategoryHint)
			}
			return set("Smart-home accessory", "IoT", "advertised", "HomeKit accessory protocol advertised by the device")
		}
	}
	hostname := strings.ToLower(strings.TrimSuffix(name, "."))
	switch {
	case strings.HasPrefix(hostname, "eero-") || strings.HasPrefix(hostname, "eero."):
		c.Manufacturer = "eero"
		return set("Mesh Wi-Fi router", "Network equipment", "hostname inference", "Advertised hostname identifies the eero product family")
	case strings.HasPrefix(hostname, "android") && (hostname == "android" || strings.HasPrefix(hostname, "android-") || strings.HasPrefix(hostname, "android_") || strings.HasPrefix(hostname, "android.")):
		return set("Android device", "Mobile devices", "hostname inference", "Android hostname; phone versus tablet/TV is not established")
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
				return set("Printer", "Printers & scanners", "corroborated", "Printer hostname pattern and a responding printing port")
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
	if len(f.Advertisements) == 0 {
		c.Evidence = append(c.Evidence, "No device-type service advertisement was obtained. A generic hostname or interface vendor does not establish a product type.")
	}
	if c.Model == "" {
		c.Evidence = append(c.Evidence, "No product model was returned by the queried metadata sources. The device may not advertise one or may not respond to these queries.")
	}
	if c.Model != "" {
		c.Reason = "A model string was recorded, but no supported device-type evidence was returned."
	} else {
		c.Reason = "No identifying product model or supported device-type service was recorded."
	}
	return c
}

func categoryGroup(category, fallback string) string {
	switch category {
	case "Laptop", "Computer", "Desktop", "Workstation":
		return "Computers"
	case "Phone", "Tablet", "Android device":
		return "Mobile devices"
	case "Printer", "Scanner", "Multifunction printer":
		return "Printers & scanners"
	case "Mesh Wi-Fi router", "Router", "Access point", "Network switch":
		return "Network equipment"
	case "Apple TV", "Android TV", "Casting/media device", "AirPlay media device", "Media renderer", "Game console", "Television", "TV streaming device", "Smart speaker":
		return "Media & entertainment"
	case "Storage server", "Media server", "Server":
		return "Storage & servers"
	}
	return fallback
}

func advertisedCategory(role string) (string, string) {
	// Require a complete standard device-type token; incidental text is not a role.
	parts := strings.Split(strings.ToLower(role), ":")
	if len(parts) != 5 || parts[0] != "urn" || parts[1] != "schemas-upnp-org" || parts[2] != "device" {
		return "", ""
	}
	switch parts[3] {
	case "internetgatewaydevice":
		return "Router", "Network equipment"
	case "wandevice", "landevice":
		return "Network component", "Network equipment"
	case "wlanaccesspointdevice":
		return "Access point", "Network equipment"
	case "printer":
		return "Printer", "Printers & scanners"
	case "scanner":
		return "Scanner", "Printers & scanners"
	case "mediarenderer":
		return "Media renderer", "Media & entertainment"
	case "mediaserver":
		return "Media server", "Storage & servers"
	case "digitalsecuritycamera":
		return "Network camera", "IoT"
	case "binarylight", "dimmablelight":
		return "Smart light", "IoT"
	case "hvac_system":
		return "Climate control system", "IoT"
	case "hvac_zonethermostat":
		return "Thermostat", "IoT"
	}
	return "", ""
}

// HomeKit category hints describe the advertised accessory role, including virtual
// bridges. They are not product fingerprints. Reference: https://developers.homebridge.io/HAP-NodeJS/enums/Categories.html
func homeKitCategory(hint string) (string, string) {
	switch hint {
	case "2":
		return "Smart-home bridge", "IoT"
	case "3":
		return "Smart fan", "IoT"
	case "4":
		return "Garage-door controller", "IoT"
	case "5":
		return "Smart light", "IoT"
	case "6":
		return "Smart lock", "IoT"
	case "7":
		return "Smart outlet", "IoT"
	case "8", "15":
		return "Smart switch", "IoT"
	case "9":
		return "Thermostat", "IoT"
	case "10":
		return "Sensor", "IoT"
	case "11":
		return "Security system", "IoT"
	case "12":
		return "Smart door", "IoT"
	case "13", "14":
		return "Window controller", "IoT"
	case "17":
		return "Network camera", "IoT"
	case "18":
		return "Video doorbell", "IoT"
	case "19", "20", "21", "22", "23":
		return "Climate appliance", "IoT"
	case "28", "29", "30":
		return "Water/irrigation controller", "IoT"
	case "16":
		return "Wi-Fi extender", "Network equipment"
	case "27", "33":
		return "Router", "Network equipment"
	case "24":
		return "Apple TV", "Media & entertainment"
	case "25", "26":
		return "Smart speaker", "Media & entertainment"
	case "31":
		return "Television", "Media & entertainment"
	case "34":
		return "Audio receiver", "Media & entertainment"
	case "35", "36":
		return "TV streaming device", "Media & entertainment"
	}
	return "", ""
}
