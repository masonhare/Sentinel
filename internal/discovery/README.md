# Built-in local discovery and device identification

Sentinel discovers devices using native Windows SendARP and ICMP probes, or ICMP
and the OS neighbor table on other platforms. Normal startup scopes discovery to
its selected capture interface. Private on-link IPv4 /20 through /30 subnets are
supported; SENTINEL_DISCOVERY_CIDR can narrow the scope. No external scanner is
launched. Discovery-only inventory does not create packet observations or totals.

The collector retains DHCP, mDNS and LLMNR names and MAC evidence. Identification
adds local/reverse DNS, mDNS reverse-PTR and correlated DNS-SD PTR/SRV/TXT/address
records, UPnP metadata, native HTTP/SSH inspection, and read-only IPP printer
attributes. IPP uses Get-Printer-Attributes only: no print job or raw printing-port
payload is sent. Model records must be associated with the queried device. Local
computer identification uses OS chassis/manufacturer/model metadata when available.

Directly advertised categories/models take precedence over hostname inference.
Examples include printer models, Google Cast, Android TV, AirPlay and HomeKit
services, and Apple model identifiers. Product-family hostnames identify eero mesh
routers, Android devices and YoLink devices with explicitly labeled inference.
An HP printer hostname plus a responding printing port is corroborated evidence.
An open printing port or NIC manufacturer by itself is insufficient to claim a
printer. Model text is reported only when provided by a protocol or local system.

The API returns category, group, model, manufacturer, confidence label and evidence.
The UI distinguishes device manufacturer from network-interface vendor and uses
classification groups for Laptop/IoT filters. Unknown devices stay unknown; generic
Android names alone do not identify a specific phone model. Manual labels do not
change device IDs or baseline/history keys. No external fingerprinting upload,
OS-scanner executable or installation prompt is used.

Sweeps repeat every ten minutes, with a three-minute budget and 32 native workers.
Identification runs four workers with a 12-second per-device budget and five-minute
retry spacing. New observed identities are considered every 30 seconds. Timeouts
mean incomplete coverage and remain visible. IPv6 uses observed-address metadata;
its address space is not swept. Active probes may be visible in capture and affect
findings/baselines. Collection visibility is not expanded by device discovery.

UPnP/HTTP reads are size/time bounded. Remote description hosts, redirects, proxies,
logins and certificate bypasses are excluded. Names and advertised metadata are
network evidence, not authenticated identity. Private/randomized and ambiguous MAC
addresses remain explicitly qualified. oui.tsv is the IEEE MA-L snapshot from
https://standards-oui.ieee.org/oui/oui.csv, downloaded 2026-10-19 (40,347 prefixes);
MA-M/MA-S are not included.
