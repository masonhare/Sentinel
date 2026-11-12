package demo

// deviceSpec defines authored demonstration roles, never production identification rules.
type deviceSpec struct {
	ID, Name, Category, Group, Protocol, Transport string
	Port                                           int
}

var catalog = []deviceSpec{
	{"10.77.0.10", "workstation", "Desktop", "Computers", "ssh", "tcp", 22},
	{"10.77.0.11", "printer", "Printer", "Printers & scanners", "ipp", "tcp", 631},
	{"10.77.0.12", "IoT sensor", "IoT sensor", "IoT", "mqtt", "tcp", 1883},
	{"10.77.0.13", "laptop", "Laptop", "Computers", "mdns", "udp", 5353},
	{"10.77.0.14", "phone", "Phone", "Mobile devices", "quic", "udp", 443},
	{"10.77.0.15", "router", "Router", "Network equipment", "ntp", "udp", 123},
	{"10.77.0.16", "smart TV", "Smart TV", "Media & entertainment", "ssdp", "udp", 1900},
	{"10.77.0.17", "NAS", "NAS", "Storage & servers", "smb", "tcp", 445},
	{"10.77.0.18", "unidentified device", "Unknown device", "Unknown", "udp", "udp", 9999},
}

func specFor(id string) deviceSpec {
	for _, s := range catalog {
		if s.ID == id {
			return s
		}
	}
	panic("unknown demo fixture: " + id)
}
