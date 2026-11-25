export const PROTOCOL_DEFINITIONS: Record<string, string> = {
  mDNS: "Multicast DNS: Used for zero-configuration name resolution on local subnets without a unicast DNS server (UDP port 5353).",
  LLMNR:
    "Link-Local Multicast Name Resolution: Legacy Windows host name resolution protocol on local link (UDP port 5355).",
  NBNS: "NetBIOS Name Service: Broadcast-based name query protocol common in older Windows/Samba networks (UDP port 137).",
  SSDP: "Simple Service Discovery Protocol: Part of UPnP, used to advertise and discover devices/services (UDP port 1900).",
  DHCP: "Dynamic Host Configuration Protocol: Assigns IP addresses and network configuration dynamically to endpoints (UDP 67/68).",
  DNS: "Domain Name System: Translates human-readable domain names into IP addresses (UDP/TCP port 53).",
  NTP: "Network Time Protocol: Synchronizes computer clock times over packet-switched variable-latency data networks (UDP port 123).",
  TLS: "Transport Layer Security: Cryptographic protocol providing end-to-end communications security over networks.",
  HTTP: "Hypertext Transfer Protocol: Unencrypted web application protocol (TCP port 80).",
  HTTPS:
    "Hypertext Transfer Protocol Secure: Encrypted web traffic over TLS (TCP port 443).",
  SSH: "Secure Shell: Cryptographic network protocol for operating network services securely over an unsecured network (TCP port 22).",
  SNMP: "Simple Network Management Protocol: Collects and organizes information about managed devices on IP networks (UDP 161/162).",
  ARP: "Address Resolution Protocol: Maps network layer IP addresses to link layer physical MAC addresses.",
  ICMP: "Internet Control Message Protocol: Network diagnostic and error-reporting protocol used by ping and traceroute.",
  "NetFlow v5":
    "Cisco NetFlow v5: Fixed-format 30-byte IP flow record protocol for exporting bandwidth and volume statistics.",
  "NetFlow v9":
    "Cisco NetFlow v9: Template-based extensible flow export protocol supporting IPv6, MPLS, and BGP attributes.",
  IPFIX:
    "IP Flow Information Export (RFC 7011): Standardized extensible telemetry protocol based on NetFlow v9.",
};

export const DEVICE_CATEGORY_EXPLANATIONS: Record<string, string> = {
  Workstation:
    "Workstation: Desktop or workstation endpoint actively operated by a user for computing tasks.",
  "Desktop or workstation":
    "Desktop or workstation: General computing workstation or personal computer on the local network.",
  "Mobile devices":
    "Mobile devices: Portable smartphones, tablets, or wearable network devices frequently moving across APs.",
  "Network equipment":
    "Network equipment: Core infrastructure devices such as routers, managed switches, firewalls, and gateways.",
  "Server or appliance":
    "Server or appliance: Dedicated backend server, storage appliance (NAS), or infrastructure service.",
  IoT: "Internet of Things: Smart home sensors, embedded appliances, smart plugs, or environmental monitors.",
  Printer:
    "Printer / Peripheral: Network printing or multifunction peripheral devices.",
  "Unknown device":
    "Unknown device: Device without sufficient behavioral or fingerprint clues to establish a definitive hardware class.",
  Unknown:
    "Unknown: Unclassified network endpoint requiring additional observation or discovery probes.",
};

export const RISK_CRITERIA: Record<string, string> = {
  critical:
    "Critical risk: Severe deviation with high probability of compromise, unauthorized external exfiltration, or destructive activity.",
  high: "High risk: Substantial behavioral deviation such as large volume bursts, unknown foreign destinations, or off-hours anomalous transfers.",
  medium:
    "Medium risk: Moderate anomaly such as new local communication pattern, unexpected protocol use, or unusual connection frequency.",
  low: "Low risk: Minor deviation from learned baseline, informational notice, or newly observed benign peer endpoint.",
};
