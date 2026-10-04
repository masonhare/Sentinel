# Live Network Collection Adapters (W3-10)

## Overview

Project Sentinel monitors controlled small networks by collecting traffic metadata, establishing behavioral baselines, detecting deviations, and presenting evidence for review. In accordance with the project brief (`Sentinel.pdf`), collection focuses strictly on **network metadata and traffic behavior** rather than attempting to decrypt or inspect payload contents.

Task **W3-10** introduces live network collection adapters implementing the core `collect.Collector` interface:

```go
type Collector interface {
    Collect(ctx context.Context) ([]core.Observation, error)
}
```

Two complementary collection adapters are provided in `internal/collect`:
1. **`PacketCollector`**: Pure Go packet-level capture reader for live PCAP streams, virtual taps, and capture files without native C library dependencies (`cgo`/`libpcap`).
2. **`FlowLogCollector`**: Router flow log adapter supporting NetFlow v5 binary datagrams, line-delimited JSON flow events, and CSV flow logs from consumer and prosumer routers (OpenWrt, pfSense, Ubiquiti, MikroTik).

Both adapters use `collect.DeviceMapper` to resolve local devices and distinguish monitored devices from external destinations.

---

## 1. Device Attribution and Mapping (`DeviceMapper`)

`collect.DeviceMapper` correlates raw network identifiers (IP addresses and MAC addresses) with monitored device entities:

- **Local Network Detection**: Identifies whether an endpoint belongs to the monitored network. Supports user-configured CIDRs (`AddLocalSubnet("192.168.1.0/24")`) and defaults to standard private blocks (RFC 1918 `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, RFC 4193 `fd00::/8`, and loopbacks).
- **Endpoint Attribution**:
  - **Outbound**: Local IP/MAC mapped to `DeviceID`; remote IP becomes `Destination`.
  - **Inbound**: Monitored local destination mapped to `DeviceID`; remote sender becomes `Destination`.
  - **Local-to-Local**: Local sender becomes `DeviceID`; local receiver becomes `Destination` (e.g. laptop contacting local printer).
- **Friendly Naming**: Static mappings translate addresses to configured names (e.g., `192.168.1.10 -> laptop-a`, `aa:bb:cc:dd:ee:ff -> camera-front`), falling back to raw IP if unmapped.

---

## 2. Packet Capture Collector (`PacketCollector`)

`collect.PacketCollector` parses binary PCAP streams supplied by an `io.Reader` (such as a live pipe, FIFO, capture socket, or static file).

### Supported Formats & Protocols

- **PCAP Encodings**: Big-endian and little-endian magic bytes; microsecond (`0xa1b2c3d4`) and nanosecond (`0xa1b23c4d`) timestamp resolutions.
- **Link Types**: Ethernet II (LinkType 1), Linux cooked capture (SLL, LinkType 113), and Raw IPv4 (LinkType 12).
- **Encapsulations**: IEEE 802.1Q VLAN tagging (EtherType `0x8100`).
- **Network Layer**: IPv4 and IPv6 packet headers.
- **Transport & Application Classification**:
  - TCP, UDP, ICMP, ICMPv6.
  - Well-known port identification:
    - 443, 8443 $\rightarrow$ `https`
    - 80, 8080 $\rightarrow$ `http`
    - 53 $\rightarrow$ `dns`
    - 22 $\rightarrow$ `ssh`
    - 554 $\rightarrow$ `rtsp`
    - 631 $\rightarrow$ `ipp`
    - 123 $\rightarrow$ `ntp`
    - 1883, 8883 $\rightarrow$ `mqtt`

### Aggregation Rules

Packets within the collection pass are aggregated by conversation key: `(DeviceID, Destination, Protocol)`.
- **Bytes**: Sum of wire packet lengths observed during the interval.
- **Connections**: Packet/flow observation count.
- **ObservedAt**: UTC timestamp of the latest packet observed in the batch.

---

## 3. Router Flow Log Collector (`FlowLogCollector`)

`collect.FlowLogCollector` ingests network flow metadata exported by test routers and network devices.

### Supported Flow Formats

1. **NetFlow v5 Binary**: Standard 24-byte NetFlow v5 header and 48-byte flow records emitted by routers over UDP (e.g. port 2055). Extracts source/destination IP, destination port, protocol number, packet count, and byte volume.
2. **Line-Delimited JSON**: JSON lines with either Sentinel field names (`deviceId`, `destination`, `protocol`, `bytes`, `connections`, `timestamp`) or router export fields (`src_ip`, `dst_ip`, `proto`, `bytes`, `packets`, `time`).
3. **CSV Logs**: Comma-separated flow records with header row support.
4. **Auto-Detection**: Inspects initial stream bytes to detect binary NetFlow v5, JSON, or CSV formats automatically.

---

## 4. Error Handling and Contracts

- **Empty Streams**: Empty streams or non-IP traffic return `collect.ErrNoObservations`.
- **Context Cancellation**: Both collectors check `ctx.Done()` during stream processing and exit promptly with `ctx.Err()`.
- **Validation**: All produced observations are validated against `core.Observation.Validate()` before returning to the caller.
- **Safe Bounds**: Guarded against oversized frames ($> 65,535$ bytes) and corrupt packet headers.

---

## 5. Usage Example

```go
// 1. Set up device mapping
mapper := collect.NewDeviceMapper()
mapper.AddLocalSubnet("192.168.1.0/24")
mapper.MapIP("192.168.1.50", "laptop-a")
mapper.MapIP("192.168.1.20", "printer-office")

// 2. Instantiate collector from a capture stream or file
file, _ := os.Open("capture.pcap")
defer file.Close()
collector := collect.NewPacketCollectorFromReader(file, collect.WithDeviceMapper(mapper))

// 3. Ingest into Sentinel storage
service, _ := ingest.New(collector, observationStore)
observations, err := service.Ingest(ctx)
```
