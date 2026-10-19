# Live Network Collection Adapters (W3-10 & W5-05)

## Overview

Project Sentinel monitors controlled small networks by collecting traffic metadata, establishing behavioral baselines, detecting deviations, and presenting evidence for review. In accordance with the project brief (`Sentinel.pdf`), collection focuses strictly on **network metadata and traffic behavior** rather than attempting to decrypt or inspect payload contents.

The collection subsystem provides both static file ingestion (W3-10) and continuous streaming ingestion (W5-05) implementing the core `collect.Collector` interface:

```go
type Collector interface {
    Collect(ctx context.Context) ([]core.Observation, error)
}
```

Two complementary collection adapters are provided in `internal/collect`:
1. **`PacketCollector` & `StreamingPacketCollector`**: Pure Go packet-level capture reader for live PCAP streams, named pipes / FIFOs, virtual taps, live sockets, and growing capture files without native C library dependencies (`cgo`/`libpcap`).
2. **`FlowLogCollector` & `NetFlowListener`**: Router flow log adapter and live UDP daemon supporting NetFlow v5 binary datagrams, line-delimited JSON flow events, and CSV flow logs from consumer and prosumer routers (OpenWrt, pfSense, Ubiquiti, MikroTik).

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

## 2. Packet Capture Collector (`PacketCollector` & `StreamingPacketCollector`)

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

## 3. Router Flow Log Collector (`FlowLogCollector` & `NetFlowListener`)

`collect.FlowLogCollector` ingests network flow metadata exported by test routers and network devices.

### Supported Flow Formats

1. **NetFlow v5 Binary**: Standard 24-byte NetFlow v5 header and 48-byte flow records emitted by routers over UDP (e.g. port 2055). Extracts source/destination IP, destination port, protocol number, packet count, and byte volume.
2. **Line-Delimited JSON**: JSON lines with either Sentinel field names (`deviceId`, `destination`, `protocol`, `bytes`, `connections`, `timestamp`) or router export fields (`src_ip`, `dst_ip`, `proto`, `bytes`, `packets`, `time`).
3. **CSV Logs**: Comma-separated flow records with header row support.
4. **Auto-Detection**: Inspects initial stream bytes to detect binary NetFlow v5, JSON, or CSV formats automatically.

---

## 4. Continuous Streaming Collection (W5-05)

Task **W5-05** extends collection adapters to support continuous streaming ingestion without manual capture stops or unbounded memory growth.

### Streaming Buffer Architecture (`StreamingBuffer`)

Both streaming adapters use a thread-safe `StreamingBuffer` to accumulate metadata observations in memory during each flush interval:
- **Bounded Memory**: Maximum capacity ceiling (`maxEntries`, default 10,000 unique conversation keys). When the buffer is full, subsequent additions trigger early flushes or backpressure.
- **In-Place Aggregation**: Observations sharing the same conversation key `(DeviceID, Destination, Protocol)` are aggregated in place (summing byte volumes and packet/connection counts, updating `ObservedAt` to the latest observed packet timestamp).
- **Periodic Cadence**: Flush intervals are governed by a configurable ticker (`SENTINEL_STREAM_FLUSH_INTERVAL`, default `10s`). When the ticker fires, the active buffer is drained and flushed atomically to `ingest.Service.IngestBatch(ctx, observations)`.
- **Deterministic Ordering**: Flushed batches are deterministically sorted by `(DeviceID, Destination, Protocol, ObservedAt)` ensuring idempotent processing.

### Continuous PCAP Ingestion (`StreamingPacketCollector`)

`collect.StreamingPacketCollector` supports:
1. **Streaming Readers & Named Pipes / FIFOs**: Continuously ingests packets chunk-by-chunk from any `io.Reader` (such as `dumpcap` or `tcpdump` stdout piped into Sentinel).
2. **Growing Capture Files (File Tailing)**: Configured with `WithStreamingTail(true)`, the collector reads up to the current end-of-file, sleeps briefly (50ms) for new packet data, and checks context cancellation, allowing live capture files to be continuously analyzed without restarting.

W5-09 wires `SENTINEL_PCAP_STREAM=true` to tail regular files automatically.
Temporary EOF inside a global header, packet header, or payload waits for more
bytes without discarding partial reads. EOF polling is 25 ms. Non-regular inputs
retain normal stream EOF semantics. Capture files must be append-only classic
PCAP; rotation/truncation and persisted restart offsets are not supported.
Streaming flushes persist data once per delivered batch; scheduled analysis
drains activity notifications without saving the same records again and compares
the affected windows using their stored observations. These windows may still be
in progress. Set `SENTINEL_ANALYSIS_INTERVAL` above zero for ongoing detection;
with `0s`, streaming still stores observations but does not schedule detection.
See [the Windows live-capture commands](demo.md#13-w5-09-continuous-capture-on-windows)
for dumpcap, backend, and frontend setup. The Windows capture script automatically
selects an active physical Wi-Fi/Ethernet adapter, preferring the lowest combined
default-route/interface metric, and invokes dumpcap. It matches adapters by GUID
and supports an explicit interface override. The Go backend does not launch
dumpcap itself.

### Live NetFlow v5 UDP Listener Daemon (`NetFlowListener`)

`collect.NetFlowListener` binds a UDP socket to receive NetFlow v5 datagrams in real time:
- Configurable listen address (e.g. `:2055` or `0.0.0.0:2055`).
- Validates 24-byte NetFlow v5 global header and parses up to 30 flow records (48 bytes each) per UDP packet.
- Resolves device endpoints via `attributeIPEndpoints` and maps transport protocols to canonical application identifiers (`dns`, `http`, `https`, `ntp`, etc.).
- Aggregates records into `StreamingBuffer` and flushes batches to the observation store periodically.

### Graceful Shutdown & Buffer Draining

Streaming components implement clean termination semantics:
- Context cancellation terminates read loops immediately.
- For UDP listeners, the network socket is closed promptly to unblock active `ReadFrom` system calls.
- Active buffers are drained and persisted using an independent bounded timeout context (`3s`) to ensure no inflight observations are dropped during shutdown.

---

## 5. Configuration Reference

| Environment Variable | Type | Default | Description |
|----------------------|------|---------|-------------|
| `SENTINEL_COLLECTOR_SOURCE` | string | `""` | Collector source (`fixture`, `pcap`, `flow`, `netflow`, `none`). Inferred if omitted. |
| `SENTINEL_PCAP_PATH` | string | `""` | Path to capture file, named pipe, or FIFO. |
| `SENTINEL_PCAP_STREAM` | bool | `false` | Enable continuous streaming / tailing mode for PCAP collector. |
| `SENTINEL_FLOW_PATH` | string | `""` | Path to router flow log file (JSON, CSV, or NetFlow v5). |
| `SENTINEL_FLOW_FORMAT` | string | `"auto"` | Format of flow log file (`auto`, `json`, `csv`, `netflow5`). |
| `SENTINEL_NETFLOW_LISTEN_ADDR` | string | `""` | UDP listen address for live NetFlow v5 datagrams (e.g. `:2055`). Automatically sets collector source to `netflow`. |
| `SENTINEL_STREAM_FLUSH_INTERVAL` | duration | `10s` | Flush cadence for streaming packet collector and NetFlow UDP listener. |

---

## 6. Usage Examples

### Continuous PCAP Streaming via Named Pipe or Live Tail

```go
streamCollector, err := collect.NewStreamingPacketCollector(
    collect.WithStreamingPacketFile("/var/log/traffic.pcap"),
    collect.WithStreamingTail(true),
    collect.WithStreamingInterval(10 * time.Second),
    collect.WithStreamingFlush(func(ctx context.Context, obs []core.Observation) error {
        _, err := ingestService.IngestBatch(ctx, obs)
        return err
    }),
)
if err != nil {
    log.Fatal(err)
}
defer streamCollector.Close()

// Start background streaming
if err := streamCollector.Start(ctx); err != nil {
    log.Fatal(err)
}
```

### Live UDP NetFlow v5 Listener

```go
listener, err := collect.NewNetFlowListener(":2055",
    collect.WithNetFlowInterval(10 * time.Second),
    collect.WithNetFlowFlush(func(ctx context.Context, obs []core.Observation) error {
        _, err := ingestService.IngestBatch(ctx, obs)
        return err
    }),
)
if err != nil {
    log.Fatal(err)
}
defer listener.Close()

// Start listening and flushing
if err := listener.Start(ctx); err != nil {
    log.Fatal(err)
}
```
