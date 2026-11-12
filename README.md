# Project Sentinel

Project Sentinel is a Go-based small-network monitoring and behavioral analysis project. Its goal is to help users answer: what changed on this network, and is there enough evidence to investigate?

The project focuses on metadata and behavior rather than encrypted payload inspection. It is not intended to replace Wireshark, Zabbix, ntopng, an IDS, or a SIEM. The core value is comparing current observations against historical baselines and surfacing meaningful deviations.

## Core Workflow

### Current desktop milestone

The current workflow is desktop capture, observed-device inventory, baseline
learning and approval, change detection, and investigation through the website.
Docker/Compose and Linux service packaging are available; host-specific capture
validation is still required. Mobile collection belongs to next semester.

Desktop capture sees this computer's traffic and some local announcements; it
cannot establish visibility of other devices' downloads. The unfinished router
setup/source-switching feature has been removed. `start.cmd` always starts desktop
capture and ignores old router-selection settings. Existing PCAP import and
configured flow collectors remain available independently of this launcher.

### Windows live demo: one terminal

Install Go, Node/npm, and Wireshark with Npcap. Stop any old backend/frontend
processes, then run from the project folder:

```powershell
.\start.cmd
```

The launcher selects active Wi-Fi/Ethernet, starts dumpcap, builds/starts Go,
starts Vite, waits for readiness, and opens the website. Ctrl+C stops its processes.
It uses the dedicated `.sentinel/live.db` database, independent of demo files and
old database environment settings. On the dashboard choose **Start baseline learning**,
review the proposed device profiles, then **Approve this baseline** for each device.
Capture continues throughout. Approved profiles remain fixed; **Relearn baseline**
creates a new review period and preserves the old versions. No manual timestamps
are needed. Demo mode needs six complete 10-second windows and three active windows;
standard mode needs thirty complete minute windows and five active windows.
Both are provisional; timing alerts require seven days of history with six days
of capture coverage. Use `start.cmd --database PATH` to explicitly choose a different live database. Local captures/logs and the
compiled backend stay in ignored `.sentinel/` folders. See [the demo guide](docs/demo.md)
for baseline training, AI setup, and feature checks.

### Analysis flow

1. Collect network device and traffic metadata.
2. Extract features such as device activity, destinations, protocols, volume, timing, and connection frequency.
3. Store historical observations.
4. Build a behavioral baseline for a controlled small network.
5. Detect meaningful changes from the baseline.
6. Present evidence and risk context for user review.

## Architecture and Milestones

- **Week 1**: Domain models (`core.Observation`, `core.BehavioralChange`), in-memory change store, health checks, environment configuration, and fixture adapter.
- **Week 2**: Observation ingestion pipeline (`ingest.Service`), feature extraction (`baseline.ExtractFeatures`), baseline modeling and learning (`baseline.Build`), SQLite and in-memory observation and baseline stores (`store.SQLiteObservationStore`, `store.SQLiteBaselineStore`), multi-rule change detector (`detect.Detector`), controlled scenario evaluation with scoring metrics (`evaluate.Run`, `cmd/evaluate`), and end-to-end application wiring (`app.App`).
- **Week 3**: HTTP REST API for observations, baselines, devices, and changes; review triage endpoints; frontend dashboard integration; and live network collection adapters.
- **Week 4**: Local PCAP import, configurable collection sources, durable findings persistence in SQLite, baseline training from stored observations, replay deduplication, and release smoke checks.
- **Week 5 (In Progress)**: Multi-day behavioral evaluation and scaling benchmark (`cmd/evaluate-benchmark`), analyst investigation notes and review annotations, operational alerting and webhook notification dispatcher (`internal/alert`), decoupled AI explanation, and continuous streaming collection (`collect.StreamingPacketCollector`, `collect.NetFlowListener`).

## Repository Layout

### Week 6 operations

- Raw observations are retained for **30 days** by default. Set
  `SENTINEL_RETENTION_DAYS=0` to disable pruning. `SENTINEL_RETENTION_INTERVAL`
  defaults to `24h`; pruning also runs at startup. Findings with saved evidence,
  notes, approved baselines and device metadata are retained. Old raw traffic
  totals/queries no longer include pruned observations.
- Preview a database with
  `go run ./cmd/sentinel-prune -database .sentinel/live.db -days 30`.
  Add `-apply` to delete eligible raw rows. Back up the database before changing
  policy. Freed pages are reused; file size may not shrink immediately.
- `GET /api/health/diagnostics` reports process-lifetime collector/buffer counters,
  SQLite size/rows/connections, and webhook delivery counts/timing. Driver losses
  are explicitly unavailable. API read-auth rules apply; secrets and file paths
  are not exposed. Diagnostics are separate from startup readiness.
- Enable `SENTINEL_AUTH_ENABLED=true` with `SENTINEL_AUTH_TOKEN` and enter the token
  in website Settings. `SENTINEL_AUTH_REQUIRE_READ=true` protects reads too.
  Launcher heartbeats now include API authentication when enabled.
- Full release verification:
  `powershell -File .\scripts\check-release-week8.ps1` or
  `sh scripts/check-release-week8.sh`. Docker is required. `-SkipDocker` /
  `--skip-docker` explicitly marks the report incomplete. See
  [release readiness](docs/release-readiness.md).

| Path | Purpose |
| --- | --- |
| `cmd/sentinel` | Application entry point. |
| `cmd/evaluate` | Evaluation report runner for controlled fixtures. |
| `cmd/evaluate-benchmark` | Multi-day comparative experiment and scaling benchmark runner. |
| `cmd/import-pcap` | Local PCAP capture import tool into observation storage. |
| `cmd/train-baseline` | Historical baseline training CLI from durable observation records. |
| `internal/alert` | Operational alert dispatcher with risk thresholding, deduplication cooldown, and webhooks. |
| `internal/app` | Application layer wiring ingestion, storage, baselines, detection, and alerting. |
| `internal/baseline` | Feature extraction, baseline builder, and batch training. |
| `internal/collect` | Collection interfaces, streaming packet collector, NetFlow v5 UDP listener, fixture replays, packet/flow parsers, and canonical evaluation scenarios. |
| `internal/config` | Environment-backed runtime configuration. |
| `internal/core` | Domain types and storage interfaces for observations, baselines, and changes. |
| `internal/detect` | Behavioral change detector across device, volume, destination, and timing rules. |
| `internal/evaluate` | Fixture scoring, confusion matrix metrics, multi-day simulation, and comparative benchmarks. |
| `internal/health` | Service readiness checks. |
| `internal/httpapi` | REST API routes, triage handlers, runtime reporting, and HTTP server lifecycle. |
| `internal/ingest` | Metadata ingestion service persisting collector output. |
| `internal/store` | SQLite and in-memory implementations of observation, baseline, and change stores. |
| `frontend/` | React/Vite web dashboard scaffold. |

## Run

```powershell
go run ./cmd/sentinel
```

Sentinel performs its startup/fixture pass, then serves HTTP on port 8080
(override with `SENTINEL_PORT`). Press Ctrl+C to stop accepting requests and allow
active requests to finish. Connections are force-closed if the shutdown deadline
expires, then application-owned database stores are closed.

Set `SENTINEL_ANALYSIS_INTERVAL` to a Go duration such as `1h`, `5m`, or `30s`
to run collection, observation storage, and detection repeatedly in the
background while the HTTP server remains available. Empty collection intervals
are logged and skipped; other scheduler errors stop the process so deployment
problems are visible.

An unregistered path currently returns HTTP 404 with `{"error":"not found"}`.
The health endpoint is available:

```powershell
Invoke-RestMethod http://localhost:8080/api/health
```

It returns service, environment, ready, message, and checked (UTC). Ready uses
HTTP 200; unready uses HTTP 503. Readiness currently checks startup configuration
and cancellation, not network connectivity or an ongoing database probe.

Findings are available through `GET /api/changes` and `GET /api/changes/{id}`.
To populate a finding, start Sentinel with a fixture:

```powershell
$env:SENTINEL_FIXTURE_SCENARIO = "volume-spike"
go run ./cmd/sentinel
```

In another terminal:

```powershell
$changes = Invoke-RestMethod 'http://localhost:8080/api/changes?deviceId=laptop-a&risk=medium&status=detected'
$changes
Invoke-RestMethod "http://localhost:8080/api/changes/$($changes[0].id)"
```

Update a finding's review status using its ID:

```powershell
Invoke-RestMethod -Method Patch -Uri "http://localhost:8080/api/changes/$($changes[0].id)" -ContentType 'application/json' -Body '{"status":"reviewing","notes":"Investigating anomalous outbound backup connection","reviewedBy":"analyst-1"}'
```

Allowed targets are reviewing, explained, and dismissed. The response includes
the saved status, notes, reviewer, and timestamps; repeating the same status preserves its timestamp.
Review changes persist when SQLite is configured for findings.

Inspect a device's current normal-behavior baseline (the fixture run seeds it):

```powershell
Invoke-RestMethod http://localhost:8080/api/baselines/laptop-a
```

The response includes destinations, byte/connection ranges, training timestamps,
the measurement interval, and recurring UTC activity windows. Durations include
units, such as `1h0m0s`. A device without a saved baseline returns HTTP 404.

The list is an array (`[]` if empty), and detail is an object. Findings remain in
memory for the current process unless SQLite is configured. After stopping the fixture run, remove its setting
with `Remove-Item Env:SENTINEL_FIXTURE_SCENARIO` in the startup terminal.

`SENTINEL_TIMEOUT` bounds header/body reads, handler execution, and graceful
shutdown. Handler timeout returns HTTP 503 and cancels the request context;
handlers must respect that context. The server stays running between requests.
CORS allows `http://localhost:5173` and `http://127.0.0.1:5173` by default.
Override with comma-separated `SENTINEL_CORS_ORIGINS`. Preflight supports
GET, PATCH, POST, OPTIONS and the Content-Type header; credentials are not enabled.

To run a controlled fixture scenario through the application:

```powershell
cmd.exe /c "set SENTINEL_FIXTURE_SCENARIO=volume-spike&& go run ./cmd/sentinel"
```

### Configurable Collection Sources

In addition to fixture replays, `cmd/sentinel` can run scheduled analysis against packet captures (classic PCAP), router flow logs (JSON, CSV, NetFlow v5), or continuous live streaming collectors without code changes:

```powershell
# Run with a classic PCAP capture file (completed capture)
$env:SENTINEL_COLLECTOR_SOURCE = "pcap"
$env:SENTINEL_PCAP_PATH = "capture.pcap"
$env:SENTINEL_ANALYSIS_INTERVAL = "5m"
go run ./cmd/sentinel

# Run with continuous PCAP file tailing (growing capture)
$env:SENTINEL_COLLECTOR_SOURCE = "pcap"
$env:SENTINEL_PCAP_PATH = "live.pcap"
$env:SENTINEL_PCAP_STREAM = "true"
$env:SENTINEL_STREAM_FLUSH_INTERVAL = "10s"
$env:SENTINEL_ANALYSIS_INTERVAL = "1m"
go run ./cmd/sentinel

# Run with live NetFlow v5 UDP listener daemon (e.g. port 2055)
$env:SENTINEL_COLLECTOR_SOURCE = "netflow"
$env:SENTINEL_NETFLOW_LISTEN_ADDR = ":2055"
$env:SENTINEL_STREAM_FLUSH_INTERVAL = "10s"
$env:SENTINEL_ANALYSIS_INTERVAL = "5m"
go run ./cmd/sentinel

# Run with router flow logs (auto-detects JSON, CSV, or NetFlow v5 files)
$env:SENTINEL_COLLECTOR_SOURCE = "flow"
$env:SENTINEL_FLOW_PATH = "flows.json"
$env:SENTINEL_FLOW_FORMAT = "json" # auto, json, csv, or netflow5
$env:SENTINEL_ANALYSIS_INTERVAL = "5m"
go run ./cmd/sentinel
```

When `SENTINEL_COLLECTOR_SOURCE` is not explicitly set, Sentinel infers the source automatically if only one input (`SENTINEL_FIXTURE_SCENARIO`, `SENTINEL_PCAP_PATH`, `SENTINEL_FLOW_PATH`, or `SENTINEL_NETFLOW_LISTEN_ADDR`) is configured. Conflicting sources, invalid flow formats, or missing files fail startup immediately with actionable error messages. File descriptors are automatically closed after each collection cycle.

## Continuous Streaming Collection (W5-05)

Task **W5-05** extends Sentinel from static, completed capture files to continuous, real-time ingestion pipelines. Small networks operate 24/7; administrators cannot continually start, stop, and manually convert capture batches. Sentinel provides continuous streaming collection for both packet-level data and router flow records without unbounded memory accumulation.

See [Live Network Collection Adapters](docs/network-collection-adapter.md) for detailed protocol parsing specifications.

### Streaming Architecture & In-Memory Buffer

Continuous collection is governed by three architectural components:

1. **`collect.StreamingBuffer`**: A thread-safe aggregation buffer that groups incoming wire packets or flow records by conversation key: `(DeviceID, Destination, Protocol)`.
   - **Bounded Memory Safety**: Strictly limited to a capacity ceiling (`maxEntries`, default: 10,000 unique conversation pairs per interval). If the ceiling is reached during high traffic spikes, the buffer triggers an immediate flush before accepting new entries, preventing Out-Of-Memory (OOM) failures under heavy network load.
   - **In-Place Aggregation**: Packets belonging to the same conversation increment byte counters and connection totals while updating `ObservedAt` to the latest event timestamp.
   - **Deterministic Ordering**: Flushed observation slices are deterministically sorted by `(DeviceID, Destination, Protocol, ObservedAt)` ensuring reproducible storage and idempotent processing.
2. **Periodic Interval Flushing**: Governed by `SENTINEL_STREAM_FLUSH_INTERVAL` (default `10s`), a background ticker drains the active buffer and writes accumulated observations atomically to `ingest.Service.IngestBatch(ctx, observations)`.
3. **Graceful Cancellation & Zero-Data-Loss Draining**: On shutdown (`Ctrl+C` or context cancellation), network listeners and read loops unblock immediately, and an independent bounded timeout context (`3s`) drains and persists any active in-flight buffer before the process exits.

---

### Usage Scenario 1: Live PCAP Capture File Tailing (`SENTINEL_PCAP_STREAM=true`)

In this scenario, an external capture utility (such as Wireshark's `dumpcap` or Linux `tcpdump`) continuously writes packets to a capture file on disk. Sentinel tails the file in real time—reading up to EOF, sleeping briefly (25ms) for new packet data, and aggregating observations into measurement intervals without file locking conflicts.

#### Configuration Setup

| Variable | Requirement | Default / Recommended | Purpose |
| --- | --- | --- | --- |
| `SENTINEL_PCAP_PATH` | **Required** | `C:\captures\live.pcap` | Absolute or relative path to the growing `.pcap` capture file. |
| `SENTINEL_PCAP_STREAM` | **Required** | `true` | Enables streaming tail mode (polling on EOF) instead of exiting on EOF. |
| `SENTINEL_COLLECTOR_SOURCE` | Optional | `pcap` | Source identifier. Automatically inferred from `SENTINEL_PCAP_PATH` if omitted. |
| `SENTINEL_STREAM_FLUSH_INTERVAL` | Optional | `10s` | Buffer flush cadence for committing aggregated conversation metrics to storage. |
| `SENTINEL_DATABASE_PATH` | Optional | `sentinel.db` | SQLite database file for durable observation and baseline storage. |
| `SENTINEL_ANALYSIS_INTERVAL` | Optional | `1m` (or `5m`) | Cadence for recurring behavioral change detection across stored windows. |

#### Step 1: Start continuous capture in Terminal 1

**Windows (`dumpcap`)**:
```powershell
& "C:\Program Files\Wireshark\dumpcap.exe" -i 1 -F pcap -w C:\captures\live.pcap
```

**Linux (`tcpdump`)**:
```bash
sudo tcpdump -i eth0 -s 0 -w /var/log/sentinel/live.pcap
```

#### Step 2: Start Sentinel streaming tail in Terminal 2

**PowerShell (`setup-tail.ps1`)**:
```powershell
$env:SENTINEL_DATABASE_PATH = "sentinel.db"
$env:SENTINEL_COLLECTOR_SOURCE = "pcap"
$env:SENTINEL_PCAP_PATH = "C:\captures\live.pcap"
$env:SENTINEL_PCAP_STREAM = "true"
$env:SENTINEL_STREAM_FLUSH_INTERVAL = "10s"
$env:SENTINEL_ANALYSIS_INTERVAL = "1m"
go run ./cmd/sentinel
```

**Bash / POSIX (`setup-tail.sh`)**:
```bash
export SENTINEL_DATABASE_PATH="sentinel.db"
export SENTINEL_COLLECTOR_SOURCE="pcap"
export SENTINEL_PCAP_PATH="/var/log/sentinel/live.pcap"
export SENTINEL_PCAP_STREAM="true"
export SENTINEL_STREAM_FLUSH_INTERVAL="10s"
export SENTINEL_ANALYSIS_INTERVAL="1m"
go run ./cmd/sentinel
```

Sentinel logs `streaming collector active` and starts ingesting packets as they arrive. Observations are aggregated and flushed to `sentinel.db` every 10 seconds, while behavioral change detection runs every 1 minute against saved baselines.

---

### Usage Scenario 2: Live NetFlow v5 UDP Listener (`SENTINEL_NETFLOW_LISTEN_ADDR`)

Small-office routers, firewalls, and managed switches (e.g. pfSense, OPNsense, OpenWrt with `softflowd`, Ubiquiti UniFi / EdgeRouter, MikroTik RouterOS, or Cisco) can export standardized NetFlow v5 UDP datagrams directly to Sentinel.

#### Configuration Setup

| Variable | Requirement | Default / Recommended | Purpose |
| --- | --- | --- | --- |
| `SENTINEL_NETFLOW_LISTEN_ADDR` | **Required** | `:2055` or `0.0.0.0:2055` | UDP network address and port for the NetFlow v5 listener daemon. |
| `SENTINEL_COLLECTOR_SOURCE` | Optional | `netflow` | Source identifier. Automatically inferred when `SENTINEL_NETFLOW_LISTEN_ADDR` is set. |
| `SENTINEL_STREAM_FLUSH_INTERVAL` | Optional | `10s` | Flow aggregation window before flushing batched records to storage. |
| `SENTINEL_DATABASE_PATH` | Optional | `sentinel.db` | SQLite database path for persistent observations and device discovery. |
| `SENTINEL_ANALYSIS_INTERVAL` | Optional | `5m` | Periodic behavioral detection interval evaluating flow changes. |
| `SENTINEL_PORT` | Optional | `8080` | REST API and Web Dashboard listening port. |

> [!TIP]
> Setting `SENTINEL_NETFLOW_LISTEN_ADDR` alone automatically infers `SENTINEL_COLLECTOR_SOURCE=netflow` if `SENTINEL_COLLECTOR_SOURCE` is omitted.

#### Router / Gateway Exporter Settings

Configure your router or flow exporter to point to the host running Sentinel:

| Setting | Value | Notes |
| --- | --- | --- |
| **Protocol / Version** | `NetFlow v5` | 24-byte header, 48-byte records. (Do not select NetFlow v9 or IPFIX). |
| **Target Host / IP** | Host IP running Sentinel | e.g. `192.168.1.10` or server hostname. |
| **Target Port** | `2055` | Must match `SENTINEL_NETFLOW_LISTEN_ADDR`. |
| **Transport** | `UDP` | Datagram export. Ensure local firewall permits UDP ingress on this port. |
| **Active Flow Timeout** | `60s` | Recommended exporter timeout to export long-lived flows promptly. |

#### Starting the NetFlow Collector

**PowerShell (`setup-netflow.ps1`)**:
```powershell
$env:SENTINEL_DATABASE_PATH = "sentinel.db"
$env:SENTINEL_COLLECTOR_SOURCE = "netflow"
$env:SENTINEL_NETFLOW_LISTEN_ADDR = ":2055"
$env:SENTINEL_STREAM_FLUSH_INTERVAL = "10s"
$env:SENTINEL_ANALYSIS_INTERVAL = "5m"
go run ./cmd/sentinel
```

**Bash / POSIX (`setup-netflow.sh`)**:
```bash
export SENTINEL_DATABASE_PATH="sentinel.db"
export SENTINEL_COLLECTOR_SOURCE="netflow"
export SENTINEL_NETFLOW_LISTEN_ADDR=":2055"
export SENTINEL_STREAM_FLUSH_INTERVAL="10s"
export SENTINEL_ANALYSIS_INTERVAL="5m"
go run ./cmd/sentinel
```

#### How NetFlow Processing Works

- **Datagram Validation**: Validates the 24-byte NetFlow v5 header and decodes up to 30 flow records (48 bytes each) per UDP packet.
- **Device Attribution**: Resolves source and destination IP addresses using `collect.DeviceMapper`. Monitored local subnets (RFC 1918 `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, and RFC 4193 `fd00::/8`) are classified as local monitored devices, while remote endpoints become external destinations.
- **Port & Protocol Classification**: Translates transport protocols and destination ports into canonical application labels (`https`, `dns`, `http`, `ssh`, `ntp`, `rtsp`, etc.).
- **Durable Persistence**: Flow records are aggregated into the streaming buffer and flushed in batches every 10 seconds into SQLite observation storage.

---

### Usage Scenario 3: Continuous Ingestion via Pipes and FIFOs

To eliminate intermediate disk I/O, packet streams can be piped directly into Sentinel using Unix FIFOs or standard pipes:

#### Configuration Setup

| Variable | Requirement | Default / Recommended | Purpose |
| --- | --- | --- | --- |
| `SENTINEL_PCAP_PATH` | **Required** | `/tmp/sentinel.fifo` or `\\.\pipe\sentinel_pcap` | Filesystem path to the named pipe or FIFO. |
| `SENTINEL_PCAP_STREAM` | **Required** | `true` | Configures packet collector for unseekable streaming reads across incoming pipe chunks. |
| `SENTINEL_COLLECTOR_SOURCE` | Optional | `pcap` | Inferred automatically if `SENTINEL_PCAP_PATH` is specified alone. |
| `SENTINEL_STREAM_FLUSH_INTERVAL` | Optional | `10s` | Buffer flush cadence to observation storage. |
| `SENTINEL_DATABASE_PATH` | Optional | `sentinel.db` | Persistent SQLite database file. |
| `SENTINEL_ANALYSIS_INTERVAL` | Optional | `1m` | Cadence for recurring behavioral change detection. |

#### Linux FIFO Setup

```bash
# 1. Create a named FIFO
mkfifo /tmp/sentinel.fifo

# 2. Stream packets from dumpcap into the FIFO in the background
dumpcap -i eth0 -F pcap -w /tmp/sentinel.fifo &

# 3. Run Sentinel pointing to the FIFO with streaming enabled
export SENTINEL_DATABASE_PATH="sentinel.db"
export SENTINEL_COLLECTOR_SOURCE="pcap"
export SENTINEL_PCAP_PATH="/tmp/sentinel.fifo"
export SENTINEL_PCAP_STREAM="true"
export SENTINEL_STREAM_FLUSH_INTERVAL="10s"
export SENTINEL_ANALYSIS_INTERVAL="1m"
go run ./cmd/sentinel
```

#### Windows Named Pipe Setup

When using an external agent or capture daemon streaming to a Windows Named Pipe:

```powershell
$env:SENTINEL_DATABASE_PATH = "sentinel.db"
$env:SENTINEL_COLLECTOR_SOURCE = "pcap"
$env:SENTINEL_PCAP_PATH = "\\.\pipe\sentinel_pcap"
$env:SENTINEL_PCAP_STREAM = "true"
$env:SENTINEL_STREAM_FLUSH_INTERVAL = "10s"
$env:SENTINEL_ANALYSIS_INTERVAL = "1m"
go run ./cmd/sentinel
```

---

### Usage Scenario 4: End-to-End Autonomous Monitoring Pipeline

Continuous streaming integrates seamlessly with durable SQLite storage, scheduled behavioral analysis, and external operational alerting (W5-03):

#### Configuration Setup

| Subsystem | Variable | Requirement | Recommended Value | Purpose |
| --- | --- | --- | --- | --- |
| **Storage** | `SENTINEL_DATABASE_PATH` | **Required** | `sentinel.db` | Durable SQLite storage for observations, baselines, and findings. |
| **Ingestion** | `SENTINEL_COLLECTOR_SOURCE` | Optional | `netflow` (or `pcap`) | Active collector source selection. |
| **Ingestion** | `SENTINEL_NETFLOW_LISTEN_ADDR` | Conditional | `:2055` | UDP listen address when using NetFlow v5 daemon. |
| **Ingestion** | `SENTINEL_PCAP_PATH` | Conditional | `C:\captures\live.pcap` | Target capture file when using PCAP tailing. |
| **Ingestion** | `SENTINEL_PCAP_STREAM` | Conditional | `true` | Required when using PCAP tailing. |
| **Buffer** | `SENTINEL_STREAM_FLUSH_INTERVAL` | Optional | `10s` | Buffer aggregation cadence before persisting batches to SQLite. |
| **Detection** | `SENTINEL_ANALYSIS_INTERVAL` | **Required** | `5m` | Periodic analysis loop interval comparing observations against baselines. |
| **Alerting** | `SENTINEL_ALERT_WEBHOOK_URL` | **Required** | `https://...` | Slack, Discord, or generic webhook endpoint for immediate alerts. |
| **Alerting** | `SENTINEL_ALERT_MIN_RISK` | Optional | `high` | Minimum risk severity threshold (`low`, `medium`, `high`, `critical`). |
| **Alerting** | `SENTINEL_ALERT_COOLDOWN` | Optional | `1h` | Suppression window for unchanged repeat findings to prevent alert spam. |
| **Alerting** | `SENTINEL_ALERT_TIMEOUT` | Optional | `5s` | Outbound HTTP POST timeout for webhook dispatch. |
| **HTTP API** | `SENTINEL_PORT` | Optional | `8080` | Local HTTP API port for Web Dashboard and REST clients. |

#### Complete Startup Configuration

**PowerShell (`run-sentinel-service.ps1`)**:
```powershell
# 1. Durable SQLite Database
$env:SENTINEL_DATABASE_PATH = "sentinel.db"

# 2. Continuous NetFlow Ingestion
$env:SENTINEL_COLLECTOR_SOURCE = "netflow"
$env:SENTINEL_NETFLOW_LISTEN_ADDR = ":2055"
$env:SENTINEL_STREAM_FLUSH_INTERVAL = "10s"

# 3. Background Behavioral Analysis Cadence
$env:SENTINEL_ANALYSIS_INTERVAL = "5m"

# 4. Outbound Operational Webhook Notifications (Slack/Discord)
$env:SENTINEL_ALERT_WEBHOOK_URL = "https://discord.com/api/webhooks/1234567890/abcdefghijklmnopqrstuvwxyz"
$env:SENTINEL_ALERT_MIN_RISK = "high"
$env:SENTINEL_ALERT_COOLDOWN = "1h"
$env:SENTINEL_ALERT_TIMEOUT = "5s"

# 5. Web Service
$env:SENTINEL_PORT = "8080"
$env:SENTINEL_CORS_ORIGINS = "http://localhost:5173,http://127.0.0.1:5173"

# 6. Start Autonomous Sentinel Daemon
go run ./cmd/sentinel
```

**Production `.env` File (`sentinel.env`)**:
```dotenv
SENTINEL_DATABASE_PATH=sentinel.db
SENTINEL_COLLECTOR_SOURCE=netflow
SENTINEL_NETFLOW_LISTEN_ADDR=:2055
SENTINEL_STREAM_FLUSH_INTERVAL=10s
SENTINEL_ANALYSIS_INTERVAL=5m
SENTINEL_ALERT_WEBHOOK_URL=https://discord.com/api/webhooks/1234567890/abcdefghijklmnopqrstuvwxyz
SENTINEL_ALERT_MIN_RISK=high
SENTINEL_ALERT_COOLDOWN=1h
SENTINEL_ALERT_TIMEOUT=5s
SENTINEL_PORT=8080
SENTINEL_CORS_ORIGINS=http://localhost:5173,http://127.0.0.1:5173
```

**What happens during autonomous operation**:
1. NetFlow packets arrive continuously over UDP port 2055.
2. In-memory `StreamingBuffer` aggregates events and flushes them to `sentinel.db` every 10 seconds.
3. Every 5 minutes, Sentinel's analysis engine compares the latest observation window against stored baselines.
4. If a high or critical risk deviation occurs (e.g. unexpected destination, volume spike, new unknown device), an alert is dispatched immediately to the webhook.
5. The React web dashboard and REST API (`http://localhost:8080`) remain live and queryable throughout the process.

---

### Usage Scenario 5: Programmatic Streaming Collector API (Go)

Developers embedding Sentinel collectors into custom services or CLI utilities can instantiate streaming collectors directly using functional options:

#### Functional Options Reference

| Functional Option | Target Collector | Default | Description |
| --- | --- | --- | --- |
| `collect.WithStreamingPacketFile(path)` | PCAP | `""` | File path of the classic PCAP capture to tail. |
| `collect.WithStreamingReader(r)` | PCAP | `nil` | Custom `io.Reader` source (named pipe, socket, stdin). |
| `collect.WithStreamingTail(bool)` | PCAP | `false` | Enables polling tail loop on EOF (set to `true` for live growing files). |
| `collect.WithStreamingInterval(dur)` | PCAP | `10s` | Buffer flush interval to ingest pipeline. |
| `collect.WithStreamingMaxEntries(n)` | PCAP | `10000` | Maximum unique conversation entries before triggering early buffer flush. |
| `collect.WithStreamingFlush(fn)` | PCAP | No-op | Callback invoked on each flush: `func(ctx, []core.Observation) error`. |
| `collect.WithStreamingDeviceMapper(m)` | PCAP | RFC subnets | Custom IP/MAC-to-device mapping and local subnet classifier. |
| `collect.WithNetFlowInterval(dur)` | NetFlow | `10s` | Flow aggregation interval before flushing batched observations. |
| `collect.WithNetFlowMaxEntries(n)` | NetFlow | `10000` | Maximum unique flow conversation entries before triggering early flush. |
| `collect.WithNetFlowFlush(fn)` | NetFlow | No-op | Callback invoked on each NetFlow flush. |
| `collect.WithNetFlowDeviceMapper(m)` | NetFlow | RFC subnets | Custom IP-to-device mapping and local subnet classifier. |

#### Programmatic Go Example

```go
package main

import (
    "context"
    "log"
    "os"
    "os/signal"
    "syscall"
    "time"

    "project-sentinel/internal/collect"
    "project-sentinel/internal/core"
)

func main() {
    ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
    defer cancel()

    // Create a continuous NetFlow v5 UDP listener with custom buffer tuning
    listener, err := collect.NewNetFlowListener(":2055",
        collect.WithNetFlowInterval(10*time.Second),
        collect.WithNetFlowMaxEntries(10000),
        collect.WithNetFlowFlush(func(fCtx context.Context, obs []core.Observation) error {
            log.Printf("Flushed %d aggregated observation(s) to storage", len(obs))
            return nil
        }),
    )
    if err != nil {
        log.Fatalf("Failed to initialize NetFlow listener: %v", err)
    }
    defer listener.Close()

    // Start background ingestion
    if err := listener.Start(ctx); err != nil {
        log.Fatalf("Listener failed: %v", err)
    }

    <-ctx.Done()
    log.Println("Shutting down listener cleanly...")
}
```

## Operational Alerting and Webhook Dispatcher (W5-03)

Sentinel includes an event-driven operational alert dispatcher (`internal/alert`) that dispatches high-risk behavioral changes detected during scheduled analysis or execution cycles:

- **Notification Sinks**: Dispatches to stdout as structured JSON lines (`LogSink`) and optionally to external HTTP webhooks (`WebhookSink`) such as Slack, Discord, or generic incident response ingestion endpoints.
- **Risk Thresholding (`SENTINEL_ALERT_MIN_RISK`)**: Dispatches only findings meeting or exceeding the minimum risk threshold (`low`, `medium`, `high`, `critical`; default is `medium`).
- **Deduplication and Cooldown (`SENTINEL_ALERT_COOLDOWN`)**: Repeated detection of the same finding across successive scheduled cycles is automatically suppressed for the duration of the cooldown window (default: `1h`), preventing alert fatigue.
- **Severity Escalation and Status Reopening**: Cooldown suppression is immediately bypassed if the finding's risk escalates (e.g. `medium` to `high`) or if a previously reviewed finding (`explained` or `dismissed`) is reopened (`detected` or `reviewing`).
- **Resilient, Non-Blocking Execution**: Outbound webhook POSTs enforce a strict context timeout (`SENTINEL_ALERT_TIMEOUT`, default: `5s`). Webhook failures or timeouts are logged as warnings and never interrupt or block scheduled detection cycles.
- **Payload Format**: Standardized JSON containing alert timestamp, device ID, risk severity, rule summary, key evidence items, finding ID, and Slack/Discord-compatible message bodies (`text` and `content`).

Example configuration:

```powershell
$env:SENTINEL_ALERT_WEBHOOK_URL = "https://discord.com/api/webhooks/123456789012345678/abcdefghijklmnopqrstuvwxyz_1234567890"
$env:SENTINEL_ALERT_MIN_RISK = "high"
$env:SENTINEL_ALERT_TIMEOUT = "5s"
$env:SENTINEL_ALERT_COOLDOWN = "1h"
go run ./cmd/sentinel
```

## PCAP Import and Local Collection Validation

Sentinel supports importing classic `.pcap` capture files directly into its observation store using `cmd/import-pcap`.

### Windows Packet Capture

To capture network traffic on a Windows machine:
1. Install [Wireshark](https://www.wireshark.org/) (which includes Npcap and CLI tools like `dumpcap` and `editcap`).
2. List available network interfaces:
   ```powershell
   & "C:\Program Files\Wireshark\dumpcap.exe" -D
   ```
3. Capture traffic into classic PCAP format (`-P` flag enforces classic PCAP instead of default PCAPNG):
   ```powershell
   & "C:\Program Files\Wireshark\dumpcap.exe" -i 1 -c 100 -F pcap -w <path_to_project_root>\capture.pcap
   ```
4. If you already have a `.pcapng` capture file, convert it to classic `.pcap`:
   ```powershell
   & "C:\Program Files\Wireshark\editcap.exe" -F pcap input.pcapng capture.pcap
   ```

### Importing Captures into Sentinel

Import into memory to inspect observations without persisting (warns that results are not durable):

```powershell
go run ./cmd/import-pcap -file capture.pcap
```

Import into SQLite observation storage with friendly device names and local subnet attribution:

```powershell
# Using the -db flag
go run ./cmd/import-pcap -file capture.pcap -db sentinel.db -subnet 192.168.1.0/24 -ip-map "192.168.1.50=laptop-a,192.168.1.60=iot-printer"

# Or using the SENTINEL_DATABASE_PATH environment variable
$env:SENTINEL_DATABASE_PATH = "sentinel.db"
go run ./cmd/import-pcap -file capture.pcap -subnet 192.168.1.0/24 -ip-map "192.168.1.50=laptop-a,192.168.1.60=iot-printer"
```

Once imported, start Sentinel with the same database to serve HTTP APIs:

```powershell
$env:SENTINEL_DATABASE_PATH = "sentinel.db"
go run ./cmd/sentinel
```

Inspect the imported devices and observations via HTTP:

```powershell
# View device inventory and aggregate traffic
Invoke-RestMethod http://localhost:8080/api/devices

# Query observations for a device across a time range
Invoke-RestMethod "http://localhost:8080/api/observations?deviceId=laptop-a&start=2026-09-21T00:00:00Z&end=2026-09-22T00:00:00Z"
```

## Test

```powershell
go test ./...
```

## Fixture Metrics Report

Run the normal fixture and four controlled change scenarios:

```powershell
go run ./cmd/evaluate
```

The JSON report includes expected and detected findings, false positives, false
negatives, and detector execution time per scenario, plus overall finding counts.
See `docs/evaluation-report.md` for scoring and timing definitions.

With Sentinel running, retrieve the same fixture report over HTTP:

```powershell
Invoke-RestMethod http://localhost:8080/api/evaluation
Invoke-WebRequest http://localhost:8080/api/evaluation -OutFile evaluation-report.json
```

Each request runs an isolated evaluation without modifying stored observations,
baselines, or findings. Scoring mismatches remain visible in an HTTP 200 report;
execution failures return 500, and cancellation returns 503. These metrics measure
controlled fixtures, not live network accuracy or event-to-alert delay.

## Automated Checks (W4-07)

From the repository root on Windows, run all release checks with:

```powershell
powershell -NoProfile -File .\scripts\check-release.ps1
```

The script stops at the first failed command and restores the original working
folder. It builds the Go commands, runs backend tests with caching disabled,
installs frontend dependencies from the lockfile (`npm ci`), then runs frontend
lint and production build. Stop the frontend development server first if Windows
locks its dependencies. Tests use temporary databases and local HTTP test servers;
they do not capture network traffic or change `sentinel.db`.

Equivalent commands, also usable individually before merging:

```powershell
go build ./cmd/...
go test -count=1 -timeout 5m ./internal/... ./cmd/...
npm --prefix frontend ci
npm --prefix frontend run lint
npm --prefix frontend run build
```

Go package patterns deliberately target `internal` and `cmd` so they never traverse
`frontend/node_modules`. The full suite includes PCAP CLI import/replay, baseline
training, SQLite observation/baseline/finding reopen tests, review preservation,
HTTP API contracts, and controlled fixture evaluation scoring.

Run just the release API smoke test:

```powershell
go test -count=1 -v ./internal/httpapi -run '^TestReleaseSmokeSQLiteRestart$'
```

It ingests the volume-spike fixture into a temporary SQLite database, verifies
observations and the baseline through HTTP, saves an explained review through the
API, closes the application and server, and starts a fresh application with no
collector. It then checks readiness, unchanged observations/baseline/review,
device totals, SQLite runtime reporting, and evaluation scoring. Evaluation must
not alter the stored review. Ephemeral HTTP ports avoid needing your normal
8080 service. This is API integration coverage, not browser visual testing.

[Release checks](.github/workflows/go.yml) run on pushes and pull requests with
read-only repository permissions. The backend job uses the Go version in `go.mod`;
the frontend job uses Node 24 and `frontend/package-lock.json`. Both jobs have a
10-minute limit. Any failed build, test, install, or lint command fails its job.
The frontend job checks lint/build; this repository does not yet have a separate
frontend browser-test suite.

Local success does not confirm a GitHub Actions run. After pushing, check both
**Backend build and test** and **Frontend lint and build** in the pull request or
Actions tab. Whether a failed check blocks merging depends on repository branch
protection settings; this task does not change those settings or deploy the app.

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `SENTINEL_SERVICE_NAME` | `sentinel` | Service name used in readiness output. |
| `SENTINEL_ENV` | `development` | Runtime environment label. |
| `SENTINEL_PORT` | `8080` | HTTP server port. |
| `SENTINEL_TIMEOUT` | `5s` | HTTP request/read and shutdown timeout; write timeout has an additional second. |
| `SENTINEL_ANALYSIS_INTERVAL` | `0` (disabled) | Optional recurring analysis cadence. When set, Sentinel runs collection, storage, and detection on this interval while serving HTTP. |
| `SENTINEL_CORS_ORIGINS` | `http://localhost:5173,http://127.0.0.1:5173` | Comma-separated browser origins allowed by CORS. |
| `SENTINEL_DATABASE_PATH` | `""` (in-memory) | Optional SQLite database path. |
| `SENTINEL_COLLECTOR_SOURCE` | `none` (or inferred) | Collection source to run: `none`, `fixture`, `pcap`, `flow`, or `netflow`. Automatically inferred if only one input is specified without conflicts. |
| `SENTINEL_FIXTURE_SCENARIO` | `""` | Optional fixture scenario to replay on startup (`normal`, `new-device`, `volume-spike`, `new-destination`, `unusual-timing`). |
| `SENTINEL_PCAP_PATH` | `""` | Classic PCAP capture file path, named pipe, or FIFO when `SENTINEL_COLLECTOR_SOURCE=pcap`. |
| `SENTINEL_PCAP_STREAM` | `false` | Enable continuous streaming / live tailing mode for PCAP capture. |
| `SENTINEL_FLOW_PATH` | `""` | Router flow log file path when `SENTINEL_COLLECTOR_SOURCE=flow`. |
| `SENTINEL_FLOW_FORMAT` | `auto` | Flow log parsing format when using flow collector: `auto`, `json`, `csv`, or `netflow5`. |
| `SENTINEL_NETFLOW_LISTEN_ADDR` | `""` | UDP listen address for live NetFlow v5 datagrams (e.g. `:2055`). Automatically infers `netflow` collector source. |
| `SENTINEL_STREAM_FLUSH_INTERVAL` | `10s` | Buffer flush cadence for continuous streaming packet collection and live NetFlow UDP listener (alias `SENTINEL_STREAM_INTERVAL`). |
| `SENTINEL_ALERT_WEBHOOK_URL` | `""` | Optional HTTP/HTTPS URL for outbound operational alert webhook dispatch (Slack, Discord, or generic JSON endpoints). |
| `SENTINEL_ALERT_MIN_RISK` | `high` | Minimum risk severity threshold for dispatching operational alerts (`low`, `medium`, `high`, `critical`). |
| `SENTINEL_ALERT_TIMEOUT` | `5s` | Context timeout duration for outbound alert webhook POST requests. |
| `SENTINEL_ALERT_COOLDOWN` | `1h` | Alert deduplication cooldown period suppressing repeat notifications for unchanged findings. |

When a database path is configured, all three SQLite stores (observations, baselines,
and findings) must initialize successfully. If any fails, startup reports the database initialization error and exits without
falling back to memory. The parent directory must already exist. Without a database
path, the application uses in-memory stores.

Go callers must handle the error returned by `app.New` and call `App.Close` when
finished. Failed database initialization releases connections already opened;
`Close` releases application-opened stores, while stores supplied through options
remain the caller's responsibility.

## Frontend integration

Start the Go service at the repository root and run `npm install` followed by
`npm run dev` inside `frontend`. The dashboard defaults to live API data; Design
preview is explicitly labeled sample data. See [frontend instructions](frontend/README.md).

The UI exposes readiness, device inventory, finding filters/details/review updates,
complete baselines, device/time/protocol observation queries and JSON exports,
and full fixture evaluation reports. `GET /api/overview` supplies actual 24-hour
traffic aggregates and baseline coverage; `GET /api/runtime` supplies read-only
effective collection, scheduling, HTTP and storage configuration. Configuration
changes still use environment variables and a service restart. Findings and
review updates persist when SQLite is configured; memory-mode data does not survive
restart. No browser control starts physical live capture.


## Local network collection workflow (W4-05)

Follow the [Windows capture-to-dashboard guide](docs/local-network-collection.md)
for interface discovery, a short Wireshark/Npcap capture, PCAPNG conversion,
SQLite import, normal-baseline training, later-capture analysis, and API/UI checks.
It also covers supported flow logs, network visibility limits, and troubleshooting.
Sentinel currently reads completed files; enabling scheduled analysis does not
start physical network capture. Keep raw captures and test databases outside Git.

## Train baselines from stored observations (W4-04)

Use a historical period that you have checked represents **normal behavior**.
Training replaces the current baseline for each successfully trained device; it
must not use a known attack or `volume-spike` fixture as normal training data.
It does not change observations, findings, or review statuses.

The command reads an existing SQLite database. Supply your actual UTC capture
period (the dates below are examples), with an inclusive start and exclusive end:

```powershell
go run ./cmd/train-baseline -db .\sentinel.db -start "2026-10-01T09:00:00Z" -end "2026-10-01T12:00:00Z"
```

To train or refresh only one device:

```powershell
go run ./cmd/train-baseline -db .\sentinel.db -device "laptop-a" -start "2026-10-01T09:00:00Z" -end "2026-10-01T12:00:00Z"
```

`-db` defaults to `SENTINEL_DATABASE_PATH`. Both timestamps are required RFC3339
values with a timezone. `-measurement-window` defaults to `1h`; start and end must
align to complete UTC intervals of that duration. For example, `-measurement-window
30m` permits half-hour boundaries. This matches automatic detection's interval
alignment and avoids treating partial intervals as full normal samples.

Within each device, the trainer sums traffic per observed interval, then learns
minimum/maximum volume and connection counts, destinations, and UTC activity
hours using the existing baseline builder. Missing intervals are unknown, not
zero-traffic samples. The snapshot's learned period covers its first through last
observed interval; the JSON report separately records the entire requested period.
A single observed interval can train a baseline but provides little evidence of
normal variation.

The JSON report contains `trained`, `skipped`, `errors`, `start`, `end`, and
`measurementWindow`. Devices with no observations in the selected period are
skipped. Invalid data rejects that device completely, preserving its prior
baseline; valid devices can still train. Errors produce a nonzero exit status.
Saves are atomic per device, not across all devices. Cancellation stops further
work without undoing baselines already saved.

The reusable `baseline.Train` function also supports in-memory stores inside the
same Go process. This separate CLI cannot read another process's memory and
therefore requires SQLite. Stop scheduled collection while selecting a stable
training dataset. Start the service with the same database to view the resulting
baseline through the existing device-baseline UI or `GET /api/baselines/{deviceID}`.
Use file collection or no collector: fixture mode deliberately seeds example
baselines on startup and can overwrite training for the example device IDs.
This task adds a command, not a new browser training button.

Run the training tests (temporary databases only):

```powershell
go test -count=1 -v ./internal/baseline ./cmd/train-baseline
```


## Per-finding explanations (W5-04)

`GET /api/changes/{id}/explanation` returns an on-demand explanation of a saved
finding. Without an API key, it uses deterministic local templates. The Behavioral Analysis page now connects this endpoint through a per-finding
selector and an explicit Generate explanation button (included in W5-04).

The endpoint reads evidence and the **current** baseline, without changing
observations, baselines, findings, risk, notes, or review status. It distinguishes
historical missing-baseline findings from a baseline that exists now. Current
baselines are not assumed to be the snapshots used at detection time. Finding
evidence may be partial and is not presented as the complete measurement window.

With the updated backend running, use another Windows PowerShell terminal:

```powershell
$response = Invoke-WebRequest -UseBasicParsing "http://localhost:8080/api/changes"
$findings = ConvertFrom-Json -InputObject $response.Content
$finding = $findings | Select-Object -First 1
if ([string]::IsNullOrWhiteSpace($finding.id)) { throw "No saved finding was selected." }
$changeId = [Uri]::EscapeDataString($finding.id)
Invoke-RestMethod "http://localhost:8080/api/changes/$changeId/explanation" | Format-List
```

The response includes `changeId`, `text`, `source` (`template` or `ai`),
`baselineAvailable`, and `fallback`. Provider failures return HTTP 200 with a
local template, `fallback: true`, and a generic `fallbackReason`
(a safe provider category; see below). An unset key is normal template
mode, not a provider failure. Empty evidence uses a local insufficient-evidence
explanation without calling AI. Missing findings return 404; storage failures
return 500; canceled requests return 503 (or the existing outer request timeout).

### Optional external provider

No provider URL, model, or API key is bundled. To opt in, set these in the backend
terminal and restart the service:

| Variable | Default | Meaning |
| --- | --- | --- |
| `SENTINEL_LLM_API_KEY` | Empty | Enables external explanation requests when set. |
| `SENTINEL_LLM_ENDPOINT` | Empty | Full chat-completions HTTP(S) endpoint; required with a key. |
| `SENTINEL_LLM_MODEL` | Empty | Provider model identifier; required with a key. |
| `SENTINEL_LLM_TIMEOUT` | `2s` | Provider deadline; capped at half the service request timeout to allow fallback. |

The adapter expects a non-streaming chat-completions API accepting bearer
authentication, `model`, `messages`, `temperature`, and `max_tokens` (1024), and returning
one assistant choice with string `message.content` and `finish_reason: "stop"`.
Use an HTTPS endpoint for remote services. Endpoint URLs cannot contain embedded
credentials, query strings, or fragments, and redirects are not followed.

Only requesting the explanation endpoint invokes the provider. Collection,
training, detection, scoring, and notifications have no AI dependency. When
enabled, the provider receives a bounded sample of network evidence (up to 20
observations), recorded summary, aggregate evidence details, and limited current
baseline context. Analyst notes, reviewer identity, and the API key are excluded
from the prompt. The key is used only as an authorization header and is not
returned by runtime inspection.

The prompt prohibits inventing facts or treating a deviation as a confirmed
attack, and treats captured strings as untrusted data. Invalid, blank, oversized,
truncated, refused, failed, or timed-out responses fall back locally. These checks
and instructions do not prove AI text factually correct; AI output is labeled
and must be checked against the evidence. Explanations are not persisted or
cached, and repeated requests may make additional provider calls. No retries are
made. Automated provider tests use local mock servers. A live Gemini 3.5 Flash-Lite
response was also verified manually against a saved PCAP finding.


### Explanation provider troubleshooting

When `fallback` is true, `fallbackReason` reports a controlled diagnostic category.
`providerHttpStatus` is included for HTTP failures. No raw provider response,
endpoint URL, or key is returned.

| Reason | Meaning |
| --- | --- |
| `provider_authentication_failed` | HTTP 401: provider rejected authentication. |
| `provider_permission_denied` | HTTP 403: key/project lacks permission or access. |
| `provider_quota_or_rate_limit` | HTTP 429: quota/rate limit; does not by itself establish which limit. |
| `provider_endpoint_or_model_not_found` | HTTP 404: check the configured endpoint and model. |
| `provider_invalid_request` | HTTP 400/422: provider rejected the request format or parameters. |
| `provider_http_error` | Another non-success HTTP response; inspect the status code. |
| `provider_invalid_response` | Reply did not satisfy the expected bounded completion format. |
| `provider_output_truncated` | Provider stopped at its output token limit. |
| `provider_refused` | Provider refused or filtered the completion. |
| `provider_timeout` | Provider deadline expired. |
| `provider_unavailable` | Network/transport failure or unclassified provider failure. |

Restart the Go process after code changes before testing these categories.


### View explanations on the website (included in W5-04)

Start the updated backend with your SQLite database and, optionally, configured
LLM settings. Keep API keys only in the backend environment. Start the frontend
with `npm run dev` from `frontend`, then open Live API > Behavioral Analysis:

1. Select a device with recorded findings.
2. In Behavioral explanation, select the finding to explain.
3. Click **Generate explanation**. No AI requests are sent merely by opening the page.
4. Check the **AI-GENERATED** badge and model name, or **LOCAL TEMPLATE** label.
   Provider failures show an explicit fallback notice; API failures show an error.

The response explains one selected finding rather than concatenating every
finding summary. Changing device/finding cancels an outstanding browser request
and clears the prior result. Generate again makes a new request. Text is rendered
as plain text, and captured/generated HTML is never executed. W5-07 still covers notes editing, richer baseline comparison,
and notification settings; basic explanation display is delivered in W5-04.

### Behavioral audit reports (W5-06)

With Sentinel running, export a Markdown audit with:

```powershell
go run ./cmd/report-summary -out audit.md
```

Use `-format json` for JSON, or `-start` and `-end` with RFC3339 timestamps for a
historical period. The default is the last 24 hours. `-url` selects the running
service (default `http://localhost:8080`), so both SQLite and memory modes use the
same report logic. Existing export files are not overwritten. The matching API is
`GET /api/reports/summary?start=...&end=...&format=json` (or `markdown`).

Reports include observed address inventory, recorded traffic, differences from
current saved baselines, findings created in the period, and current review/notes
metrics. They explain capture limitations and do not claim whole-network coverage,
attack confirmation, detection accuracy, or historical review-state reconstruction.
See `docs/demo.md` for the test commands.


### W7-05: Printable audits and scheduled digests

Dashboard **Export audit HTML** downloads an audit for the selected overview period.
The standalone HTML includes inline charts and print styling; open it and use
**Print > Save as PDF**. API: `GET /api/reports/summary?format=html`. CLI:
`go run ./cmd/report-summary -format html -out audit.html` (existing files are
not overwritten). CLI authentication reads `SENTINEL_AUTH_TOKEN`.

Scheduled delivery is opt-in via `SENTINEL_DIGEST_WEBHOOK_URL`. The separate
`SENTINEL_DIGEST_INTERVAL` defaults to `168h`. Restart after configuring. The
receiver gets JSON `{id, summary, html}`, including network identities and review
notes. SQLite preserves the due time across restarts; failures retry after 15
minutes. Receivers should deduplicate the stable Idempotency-Key. Inspect
`GET /api/reports/digest` or Dashboard **Check digest schedule**. See
[demo.md](docs/demo.md) for commands and isolated tests.


### W7-06: Linux ARM64 edge package

Run `powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\check-edge.ps1`
(or `sh scripts/check-edge.sh`) with Docker running. It builds and checks Linux
AMD64/ARM64 images, runs fixture API/site/HTML export checks and writes a local
multi-platform OCI archive under `.sentinel/edge-*/`. No registry push occurs.

See [edge-deployment.md](docs/edge-deployment.md) for 64-bit Raspberry Pi
prerequisites, image transfer, authenticated NetFlow v5/file-feed Compose
configuration, mirror/TAP setup and field acceptance limits. ARM64 emulation
is not a physical appliance throughput test. These templates do not install a
capture supervisor or provide verified live-learning coverage heartbeats.


## Evaluation and presentation (W7-07)

See the [evaluation synthesis](docs/project-synthesis.md) and [timed demo script](docs/presentation-demo.md) for verified results, commands, expected outcomes and limitations.

```powershell
node .\scripts\collect-defense-evidence.mjs
```

This writes a fresh synthetic evidence bundle under `.sentinel/defense-...`; it does not modify live network data.


## Instant isolated presentation demo (W8-03)

```powershell
.\start.cmd --demo-seed
```

Opens a synthetic nine-device scenario with 12 findings covering all four deviation rules at http://127.0.0.1:8080/ using a new database each time. No live capture, discovery, AI or webhook delivery. Prepare local dependencies once before offline use. See [the demo walkthrough](docs/demo-script.md) for setup, commands, expected outcomes and safety details.

### Live monitoring verification (W8-08)

Run `node scripts/check-live.mjs` for uncached backend, inventory/launcher and frontend checks. On this Windows desktop, `node scripts/check-live.mjs --capture` additionally records four seconds of loopback traffic filtered to its own temporary HTTP server and verifies PCAP decoding. Requires dumpcap/Npcap. It never uses the presentation seeder or your live database. Results and capture are stored in a new `.sentinel/live-check-*/` directory.

See [live monitoring policy and verification](docs/live-monitoring-verification.md) for severity thresholds, delivery configuration, measured loss counters, and the limits of the checks.
