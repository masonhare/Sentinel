# W7-06 / W8-04: ARM64 appliance packaging and field deployment

## What is packaged

The Dockerfile targets Linux AMD64 and ARM64, using native build stages and Go
cross-compilation (`BUILDPLATFORM`, `TARGETOS`, `TARGETARCH`). Runtime images use
the matching Alpine architecture and run as UID/GID 10001. They include the
website, `sentinel`, `sentinel-prune` and `report-summary`. The `binaries` build
target exports those three executables for a native Linux installation.

Raspberry Pi 4/5 deployments need a **64-bit operating system**, not merely an
ARM64-capable CPU. Check `uname -m` reports `aarch64`, and use a supported 64-bit
Raspberry Pi OS/Debian installation and Docker Engine/Compose. 32-bit `armhf` is
outside this package. No Raspberry Pi hardware or throughput qualification is
implied by building or emulating an ARM64 image.

## Build and verify on a development computer

Start Docker Desktop/Engine. Docker Desktop normally provides ARM64 emulation on
an AMD64 machine; a plain Linux builder needs a native ARM64 node or configured
emulation. Do not enable privileged emulation helpers automatically.

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\check-edge.ps1
```

Linux/macOS with Node installed:

```sh
sh scripts/check-edge.sh
```

Expected: `EDGE PACKAGING CHECK PASSED`. The check builds and locally loads
`sentinel-edge:amd64` and `sentinel-edge:arm64`, inspects their architecture, runs
each with fixture data, verifies SQLite/health/static website/HTML audit export,
and exports a two-platform OCI archive. Artifacts and `report.json` are under
`.sentinel/edge-*/`. Fixture containers publish no ports, mount no host database,
drop all capabilities and have no external network access. They are cleaned up
after success or failure. No registry push occurs.

Build one architecture directly on the Pi, or on a suitable cross-builder:

```sh
docker buildx build --platform linux/arm64 --load -t sentinel-edge:arm64 .
```

For transfer without a registry, save the tested ARM64 image on the builder,
copy the resulting file to the Pi, and load it there:

```sh
docker save -o sentinel-edge-arm64.tar sentinel-edge:arm64
# After transferring the archive to the Pi:
docker load -i sentinel-edge-arm64.tar
```

The multi-platform OCI archive is an OCI distribution artifact. Use the
per-architecture Docker-save archive above when Docker-load compatibility is
required. Native binaries can be exported separately:

```sh
docker buildx build --platform linux/arm64 --target binaries --output type=local,dest=.sentinel/edge-binaries .
```

Native executable export does not include web assets or install a service.
Container deployment below is the complete website/backend package.

## Select an actual source of network traffic

| Field source | What Sentinel receives | Important boundary |
| --- | --- | --- |
| Supported router/switch NetFlow v5 exporter | Exported IPv4 flow records | Configure export on that device. Preserve original client addresses; sampling and interface selection limit coverage. NetFlow v9/IPFIX are not accepted. |
| Managed-switch SPAN/mirror destination | Copies of explicitly selected source ports/VLANs | Requires a switch with mirroring support and correct directions/VLAN configuration. |
| Passive network TAP | Copies from the tapped link | Use an appropriate TAP; some provide separate receive directions requiring separate capture inputs. |
| Ordinary laptop/Pi Wi-Fi or switched port | Traffic visible to that adapter | Promiscuous mode or Docker host networking does not make other clients' unicast internet traffic visible. |

No automatic router modification, inline interception or whole-LAN visibility is
provided. Do not place the Pi inline as a bridge/router for this deployment.

## Mode A: NetFlow v5 receiver

Run these commands **on the Linux appliance**, from the repository root. Generate
a token and keep it in the shell; do not commit it. The examples use the tested
local image tag, so loading/building the image comes first.

```sh
export SENTINEL_EDGE_TOKEN="$(openssl rand -hex 32)"
export SENTINEL_EDGE_IMAGE=sentinel-edge:arm64
export SENTINEL_EDGE_FLOW_BIND="$(hostname -I | awk '{print $1}')"
read -r -p 'Exporter IPv4 address: ' SENTINEL_EDGE_EXPORTER_IP
export SENTINEL_EDGE_EXPORTER_IP
docker compose -f packaging/edge/compose.yml config --quiet
docker compose -f packaging/edge/compose.yml up -d
docker compose -f packaging/edge/compose.yml logs --tail 50
```

Use Bash for the `read -p` command. Verify the chosen flow-bind address is the
appliance's intended LAN address when it has multiple interfaces. Configure the
exporter to send **NetFlow v5 UDP to that address, port 2055**. Restrict ingress
to the intended exporter in the appliance firewall using local administration
procedures. The exporter-IP setting additionally filters received senders.

The API binds to loopback by default and requires bearer authentication for both
reads and mutations (health alone remains public). Use an SSH tunnel from your
workstation to the Pi's port 8080 for dashboard access. Enter the API token in
Sentinel's existing authentication controls. Use TLS termination if exposing it
outside a trusted management path; the container endpoint itself is HTTP.

```sh
curl -f http://127.0.0.1:8080/api/health
curl -f -H "Authorization: Bearer $SENTINEL_EDGE_TOKEN" http://127.0.0.1:8080/api/health/diagnostics
```

Generate a known device transfer, wait for exporter flush and analysis intervals,
and verify its original client IP and byte counters. Zero rows means the feed
has not been established; do not infer that the network is idle.

## Mode B: Mirror/TAP capture into a classic PCAP feed

Configure the switch mirror **source** as the intended uplink/ports/VLANs and
both receive/transmit directions as needed. Connect the mirror **destination**
to a dedicated appliance capture NIC. Keep management on another interface.
Do not bridge the capture NIC or use it for normal user traffic. Check the
switch manual for oversubscription, VLAN tag handling and mirror-destination
restrictions; those settings are vendor-specific.

Install the host's Wireshark `dumpcap` package through its supported package
manager, and configure its capture privileges through the package's documented
group/capability setup. Grant capture privileges to the capture helper, not the
Sentinel web/backend process. First confirm `dumpcap -D` lists the actual NIC.

For an initial **bounded five-minute acceptance capture**, run on the appliance:

```sh
mkdir -p .sentinel/field-capture
chmod 700 .sentinel/field-capture
export SENTINEL_EDGE_CAPTURE_DIR="$(realpath .sentinel/field-capture)"
read -r -p 'Mirror/TAP interface from dumpcap -D: ' CAPTURE_INTERFACE
dumpcap -i "$CAPTURE_INTERFACE" -F pcap -a duration:300 -w "$SENTINEL_EDGE_CAPTURE_DIR/live.pcap"
```

This captures locally; the container's stream reader can also follow this file
while it grows. The host producer needs access to the capture NIC. The backend
only reads the file, and the container needs no raw-socket capabilities.

Before starting the PCAP compose service, give UID 10001 read/traverse access to
the directory and file with the host's ACL tooling (without making captures
world-readable), for example:

```sh
setfacl -m u:10001:rx "$SENTINEL_EDGE_CAPTURE_DIR"
setfacl -m u:10001:r "$SENTINEL_EDGE_CAPTURE_DIR/live.pcap"
export SENTINEL_EDGE_TOKEN="$(openssl rand -hex 32)"
export SENTINEL_EDGE_IMAGE=sentinel-edge:arm64
docker compose -f packaging/edge/compose-pcap.yml config --quiet
docker compose -f packaging/edge/compose-pcap.yml up -d
```

Stop the NetFlow deployment first if it uses the same host API port. Use
`docker compose ... down` **without `-v`** to preserve its database. The PCAP
deployment has a separate named database volume. Rootless Docker/user-namespace
mapping may require a corresponding host-UID ACL rather than literal 10001.

Do not configure dumpcap's default PCAPNG output: this reader requires classic
PCAP (`-F pcap`). Do not overwrite/truncate the file being followed; stop the
backend and capture producer before beginning a fresh file/run. The bounded
example stops after five minutes. A continuous field installation needs a
supervised capture producer and a tested handoff/rotation policy; this package
does not automatically install that producer or configure the switch.

## Mode C: Edge capture supervisor and live baseline learning (W8-04)

In headless Linux appliance deployments (Raspberry Pi OS 64-bit or small-office
rack appliances), the Edge Capture Supervisor (`internal/collect/supervisor.go`)
coordinates capture monitoring and synthesizes authenticated coverage heartbeats.
This enables website-driven live baseline learning and continuous drift analysis
without requiring the Windows desktop launcher.

### Architecture & Heartbeat Synthesis

1. **Continuous Pipeline Monitoring**: The supervisor checks the streaming collector
   (`StreamingPacketCollector` or `NetFlowListener`) at regular intervals (default 2s).
   It verifies that the collector process is running and that no pipeline pause has occurred.
2. **Authenticated Heartbeat Emission**: As long as the pipeline is healthy, the supervisor
   synthesizes monotonic coverage heartbeats directly to `internal/learning.Service`
   (in-process) or over HTTP via `POST /api/live/learning/heartbeat` with the required
   `X-Sentinel-Capture` header.
3. **Loss of Coverage on Pause or Crash**: If the capture tool halts, crashes, or is paused
   (`supervisor.Pause()`), heartbeats immediately cease. After 6 seconds without a heartbeat,
   the learning service marks coverage as broken, protecting model integrity from unmonitored
   traffic windows.
4. **Resumption Recovery**: When the pipeline resumes (`supervisor.Resume()`), the supervisor
   immediately emits an initial heartbeat, establishing a fresh coverage window.

### Enabling the Supervisor in Docker Compose

On your Linux appliance, generate a capture token and enable supervisor mode in either
Mode A (NetFlow) or Mode B (PCAP Stream):

```sh
export SENTINEL_EDGE_TOKEN="$(openssl rand -hex 32)"
export SENTINEL_CAPTURE_TOKEN="$(openssl rand -hex 32)"
export SENTINEL_CAPTURE_SUPERVISOR=true
export SENTINEL_EDGE_IMAGE=sentinel-edge:arm64

# For NetFlow:
docker compose -f packaging/edge/compose.yml up -d

# Or for PCAP Stream:
docker compose -f packaging/edge/compose-pcap.yml up -d
```

Verify that the dashboard's Learning panel shows active coverage without requiring the
Windows desktop launcher.

### Native Linux / systemd Service Deployment

For bare-metal installations or appliances running native binaries outside Docker, configure
systemd privilege separation:
- A privileged packet capture producer (`dumpcap` or `tcpdump`) writes PCAP stream data
  to a FIFO or rolling capture file with `CAP_NET_RAW` / `CAP_NET_ADMIN`.
- The unprivileged `sentinel` service runs under a dedicated system user (e.g., `sentinel`)
  and supervises the feed.

Example `/etc/systemd/system/sentinel.service`:

```ini
[Unit]
Description=Project Sentinel Network Security Monitor
After=network.target

[Service]
Type=simple
User=sentinel
Group=sentinel
WorkingDirectory=/var/lib/sentinel
Environment=SENTINEL_ENV=production
Environment=SENTINEL_PORT=8080
Environment=SENTINEL_DATABASE_PATH=/var/lib/sentinel/data/sentinel.db
Environment=SENTINEL_STATIC_DIR=/var/lib/sentinel/web
Environment=SENTINEL_COLLECTOR_SOURCE=pcap
Environment=SENTINEL_PCAP_PATH=/var/run/sentinel/live.pcap
Environment=SENTINEL_PCAP_STREAM=true
Environment=SENTINEL_CAPTURE_SUPERVISOR=true
Environment=SENTINEL_CAPTURE_TOKEN=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
Environment=SENTINEL_AUTH_ENABLED=true
Environment=SENTINEL_AUTH_TOKEN=secret-auth-token
ExecStart=/usr/local/bin/sentinel
Restart=on-failure
RestartSec=5s
LimitNOFILE=65535
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/lib/sentinel/data
ReadOnlyPaths=/var/run/sentinel

[Install]
WantedBy=multi-user.target
```

### Refined Collector Telemetry: Retries vs Drops

The collector pipeline distinguishes between temporary capacity pressure and permanent
observation loss in `/api/health/diagnostics`:

- `capacityRejections`: Raw count of attempts to add an observation when the in-memory
  aggregation buffer reached its configured capacity ceiling (`SENTINEL_STREAM_MAX_BUFFER`).
- `bufferRetries`: Transient backpressure events where buffer insertion was retried
  immediately following an inline buffer flush, successfully recovering the observation
  without data loss.
- `droppedRecords`: Permanent observation loss occurring only when an observation could
  not be accepted into the buffer even after an inline flush attempt.

Operators can verify healthy streaming by checking that `droppedRecords` remains 0 while
`bufferRetries` tracks resolved backpressure:

```sh
curl -s -H "Authorization: Bearer $SENTINEL_EDGE_TOKEN" http://127.0.0.1:8080/api/health/diagnostics | jq '.collector'
```

Example diagnostics payload:
```json
{
  "available": true,
  "running": true,
  "ingested": 45120,
  "capacityRejections": 2,
  "bufferRetries": 2,
  "droppedRecords": 0,
  "bufferEntries": 14,
  "bufferCapacity": 65536,
  "bufferUtilization": 0.021,
  "flushInterval": "5s",
  "unit": "attributed_packets"
}
```

## Field acceptance, storage and recovery

1. Confirm `uname -m`, Docker image architecture and an actual running backend.
2. Verify management isolation, the intended exporter or mirrored sources, and
   capture permissions. Trigger transfers from two known clients, checking both
   traffic directions. Confirm their addresses and plausible byte growth.
3. Confirm public destination addresses are peers rather than extra local
   devices. Check VLAN/link type compatibility if parsing fails or identities
   are missing. Absence of visible packets is not proof a device is offline.
4. Inspect diagnostics for ingestion, flush failures, buffer utilization and
   database/WAL growth. Driver/socket drops are unmeasured; separately inspect
   dumpcap and switch/exporter counters. Emulated fixtures establish no line-rate
   or packet-loss guarantee on a Pi.
5. Stop/restart the chosen compose deployment and confirm stored observations
   survive. Back up the SQLite database with the service stopped, including the
   complete named volume contents; do not copy an active DB without its WAL.
6. Keep the database on reliable storage and monitor disk capacity. Raw PCAP
   contains packet contents and is **not** cleaned up by observation retention.\
   Bound capture duration/size and protect/archive captures independently.
7. Record OS/architecture, appliance model/RAM/storage, monitored port/VLAN
   configuration, duration, observed counts and drops. Never claim a hardware
   throughput result using the fixture/emulation report.

Rollback: stop compose without deleting volumes, load a previously verified
image, set `SENTINEL_EDGE_IMAGE` to it and restart. Back up data before version
changes; downgrade database compatibility is not guaranteed. Do not run reset,
pruning apply or volume-delete commands as part of packaging acceptance.

## Reference behavior

- [Docker multi-platform and cross-compilation](https://docs.docker.com/build/building/multi-platform/)
- [Docker OCI/local exporters](https://docs.docker.com/reference/cli/docker/buildx/build/)
- [Docker on Raspberry Pi: ARM64 uses Debian packages](https://docs.docker.com/engine/install/raspberry-pi-os/)
- [dumpcap formats, capture interfaces and duration limits](https://www.wireshark.org/docs/man-pages/dumpcap.html)
- [Wireshark capture privilege separation](https://wiki.wireshark.org/CaptureSetup/CapturePrivileges)
