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
classification groups for category/type filters. Unknown devices stay unknown; generic
Android names alone do not identify a specific phone model. Manual labels do not
change device IDs or baseline/history keys. No external fingerprinting upload,
OS-scanner executable or installation prompt is used.

## Ranked classification and reusable fingerprints (W5-30)

Classification evaluates independent evidence and ranks local OS identity,
explicit device roles, model identifiers, device-type service advertisements,
service-product responses and qualified hostname hints. Generic AirPlay/Cast
capability has lower priority than a reported computer/phone model. Multiple
advertisements are sorted and evaluated deterministically; conflicting strong
roles remain visible in the evidence. Printing plus scanning service evidence
produces a multifunction-printer category. Port numbers alone are not product
identity proof. Scanning and printer-data-stream DNS-SD queries use the same
endpoint binding and bounded network reads as existing printer queries.

`fingerprints.json` is an embedded, versioned rule library for product-family
names and model/service text. Add an ID, category, group and a narrowly anchored
hostname, model or serviceText regex, plus positive/negative precedence tests.
Rules contain no customer IPs, MACs, personal labels or private inventories.
Known product patterns are intentionally explicit; there is no claim of universal
recognition or a proprietary crowdsourced database. Unseen models can still be
classified through standard device-role advertisements. Unsupported opaque
models, generic hostnames and NIC vendors remain insufficient on their own.
Models displayed by the API come from observed metadata, not the rule library.

UPnP friendly names remain in advertisement evidence even when reverse DNS/mDNS
already supplied a hostname. A later partial probe does not erase a previously
reported UPnP role. Refresh discovery for additional metadata; stored traffic,
baselines and device identifiers are not rewritten by classification changes.

References: [DNS-SD](https://www.rfc-editor.org/rfc/rfc6763.html),
[IANA service registry](https://www.iana.org/assignments/service-names-port-numbers/service-names-port-numbers.xhtml),
[IPP Everywhere](https://ftp.pwg.org/pub/pwg/candidates/cs-ippeve11-20200515-5100.14.pdf).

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


## Discovery follow-up (W8-11)

Subnet search reports actual address-check counts separately from identity checks,
retaining the finished result in the UI. A search can finish without finding a
product model for every responding address.

DNS-SD queries include direct and routed multicast discovery, preserve independent
response messages for PTR/SRV/TXT/address correlation, and reject other senders.
Workstation and file-sharing advertisements expose qualified roles rather than
assuming all such endpoints are laptops or NAS appliances. Nested UPnP descriptions
and model numbers are retained. Service inspection runs alongside name lookup so
slow metadata does not starve later checks. Partial service advertisements retain
previous independently observed services, bounded per identity.

Unknown rows expose available service clues. TLS validation remains enforced;
unverified certificate subjects are labeled as observations and do not authorize
fetching device content or establish a hardware category.

## Operational discovery settings

Owners can use Settings > Device discovery to choose an on-link private IPv4
subnet (/20 through /30), subnet search interval (1/5/10/30/60 minutes), and known
device recheck interval (1/5/15/30 minutes). Blank scope uses connected local
subnets. Turning off active discovery stops subnet searches and service probes;
passive traffic capture and behavioral detection continue unchanged. Captured
source addresses, IP/MAC associations, DHCP and multicast names still enter device
identity state through the packet-metadata callback, independently of active
discovery. Captured metadata does not guarantee a device type or exact model.
Active discovery runs automatically at the configured intervals; it is not a
manual search. Scope only
limits active discovery, not captured traffic or saved inventory. Rechecks are
batched, so large inventories or slow devices can take longer than the interval.

Settings are saved in the collector's SQLite learning state, synchronized to the
workspace, and preserved across restarts and network-data resets. Real and demo
collectors retain separate settings. The portal requires a connected collector and
owner access, and reports success only after the collector saves the command.
Changes cancel the previous discovery generation before starting the new one.
A subnet that is no longer on-link is not scanned; select Automatic or a subnet
on the new network. SENTINEL_DISCOVERY_CIDR supplies the initial default until
settings are saved. This feature does not add SNMP, SSH logins, WMI, custom
script execution, or detector threshold controls.
