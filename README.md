# Project Sentinel

Project Sentinel is a Go-based small-network monitoring and behavioral analysis project. Its goal is to help users answer: what changed on this network, and is there enough evidence to investigate?

The project focuses on metadata and behavior rather than encrypted payload inspection. It is not intended to replace Wireshark, Zabbix, ntopng, an IDS, or a SIEM. The core value is comparing current observations against historical baselines and surfacing meaningful deviations.

## Core Workflow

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
- **Week 4 (In Progress)**: Local PCAP import, configurable collection sources, durable findings persistence, baseline training from stored observations, operational collection workflows, and release hardening.

## Repository Layout

| Path | Purpose |
| --- | --- |
| `cmd/sentinel` | Application entry point. |
| `cmd/evaluate` | Evaluation report runner for controlled fixtures. |
| `cmd/import-pcap` | Local PCAP capture import tool into observation storage. |
| `internal/app` | Application layer wiring ingestion, storage, baselines, and detection. |
| `internal/baseline` | Feature extraction and baseline builder. |
| `internal/collect` | Collection interfaces, fixture replays, packet/flow parsers, and canonical evaluation scenarios. |
| `internal/config` | Environment-backed runtime configuration. |
| `internal/core` | Domain types and storage interfaces for observations, baselines, and changes. |
| `internal/detect` | Behavioral change detector across device, volume, destination, and timing rules. |
| `internal/evaluate` | Fixture scoring, confusion matrix metrics, and report formatting. |
| `internal/health` | Service readiness checks. |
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
Invoke-RestMethod -Method Patch -Uri "http://localhost:8080/api/changes/$($changes[0].id)" -ContentType 'application/json' -Body '{"status":"reviewing"}'
```

Allowed targets are reviewing, explained, and dismissed. The response includes
the saved status and updatedAt; repeating the same status preserves its timestamp.
Review changes are kept in memory for this process, including when SQLite is
configured for observations and baselines.

Inspect a device's current normal-behavior baseline (the fixture run seeds it):

```powershell
Invoke-RestMethod http://localhost:8080/api/baselines/laptop-a
```

The response includes destinations, byte/connection ranges, training timestamps,
the measurement interval, and recurring UTC activity windows. Durations include
units, such as `1h0m0s`. A device without a saved baseline returns HTTP 404.

The list is an array (`[]` if empty), and detail is an object. Findings remain in
memory for the current process. After stopping the fixture run, remove its setting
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

In addition to fixture replays, `cmd/sentinel` can run scheduled analysis against packet captures (classic PCAP) or router flow logs (JSON, CSV, NetFlow v5) without code changes:

```powershell
# Run with a classic PCAP capture file
$env:SENTINEL_COLLECTOR_SOURCE = "pcap"
$env:SENTINEL_PCAP_PATH = "capture.pcap"
$env:SENTINEL_ANALYSIS_INTERVAL = "5m"
go run ./cmd/sentinel

# Run with router flow logs (auto-detects JSON, CSV, or NetFlow v5)
$env:SENTINEL_COLLECTOR_SOURCE = "flow"
$env:SENTINEL_FLOW_PATH = "flows.json"
$env:SENTINEL_FLOW_FORMAT = "json" # auto, json, csv, or netflow5
$env:SENTINEL_ANALYSIS_INTERVAL = "5m"
go run ./cmd/sentinel
```

When `SENTINEL_COLLECTOR_SOURCE` is not explicitly set, Sentinel infers the source automatically if only one input (`SENTINEL_FIXTURE_SCENARIO`, `SENTINEL_PCAP_PATH`, or `SENTINEL_FLOW_PATH`) is configured. Conflicting sources, invalid flow formats, or missing files fail startup immediately with actionable error messages. File descriptors are automatically closed after each collection cycle.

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

## Automated Checks

API integration tests run a real HTTP test server with fixture-generated findings,
using both memory and SQLite observation/baseline storage. They check health,
finding queries, baseline inspection, review updates, JSON contracts, and deadline
cancellation. Finding/review storage remains in memory in both configurations.

```powershell
go test ./internal/httpapi -run TestAPIIntegration -v
```

Observation/device endpoint coverage will be added when those APIs are implemented.

The GitHub Actions workflow in `.github/workflows/go.yml` runs `go build ./...`
and `go test ./...` on pushes and pull requests. It uses the Go version declared
in `go.mod` and read-only repository permissions. A build or test failure fails
the check. View results in the repository's Actions tab or the pull request checks.

The workflow runs on GitHub after it is committed and pushed; creating the file
locally does not start a GitHub run. To run the same checks locally:

```powershell
go build ./...
go test ./...
```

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
| `SENTINEL_COLLECTOR_SOURCE` | `none` (or inferred) | Collection source to run: `none`, `fixture`, `pcap`, or `flow`. Automatically inferred if only one input is specified without conflicts. |
| `SENTINEL_FIXTURE_SCENARIO` | `""` | Optional fixture scenario to replay on startup (`normal`, `new-device`, `volume-spike`, `new-destination`, `unusual-timing`). |
| `SENTINEL_PCAP_PATH` | `""` | Classic PCAP capture file path when `SENTINEL_COLLECTOR_SOURCE=pcap`. |
| `SENTINEL_FLOW_PATH` | `""` | Router flow log file path when `SENTINEL_COLLECTOR_SOURCE=flow`. |
| `SENTINEL_FLOW_FORMAT` | `auto` | Flow log parsing format when using flow collector: `auto`, `json`, `csv`, or `netflow5`. |

When a database path is configured, both SQLite stores must initialize successfully.
If either fails, startup reports the database initialization error and exits without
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
review updates remain in memory. No browser control starts physical live capture.
