# Project Sentinel - Operations & Deployment Guide

This guide details deployment architectures, operational procedures, security sandboxing, token authentication, data retention schedules, webhook configurations, and SQLite maintenance for running Project Sentinel in production.

---

## 1. Architecture & Privilege Models

Sentinel operates as an unobtrusive, passive network monitor and behavioral triage companion. It captures network metadata, extracts device traffic features, compares live observations against trained baseline distributions, and flags anomalous behavioral drift.

```
+------------------------------------------------------------------------+
|                             Deployment Host                            |
|                                                                        |
|  +--------------------+         +-----------------------------------+  |
|  | Physical Network   |         |      Project Sentinel Container    |  |
|  | Interfaces         |         |             or Systemd            |  |
|  | (eth0, wlan0)      |         |                                   |  |
|  +---------+----------+         |  +-----------------------------+  |  |
|            |                    |  | Backend Engine (Go)         |  |  |
|            | NetFlow UDP (2055) |  | - Ingestion & Aggregation   |  |  |
|            | or Raw PCAP Stream |  | - Baseline Detector         |  |  |
|            +---------------------->| - SQLite Store (/data)      |  |  |
|                                 |  | - Embedded REST API (8080)  |  |  |
|                                 |  +--------------+--------------+  |  |
|                                 |                 |                 |  |
|                                 |  +--------------v--------------+  |  |
|                                 |  | Single-Page UI (Vite SPA)   |  |  |
|                                 |  | - Port 8080 / Static Assets |  |  |
|                                 |  +-----------------------------+  |  |
|                                 +-----------------------------------+  |
+------------------------------------------------------------------------+
```

### Linux Privilege Models (`CAP_NET_RAW`, `CAP_NET_ADMIN`)

Historically, packet sniffers required full `root` (UID 0) execution. Sentinel strictly rejects running as root in production:

1. **`CAP_NET_RAW`**: Permits binding to raw packet sockets and receiving datagrams directly from network device drivers (for promiscuous listening or custom packet headers).
2. **`CAP_NET_ADMIN`**: Enables querying network interface flags, promiscuous mode state, interface indexing, and active ARP/routing neighbors for local LAN discovery.
3. **Ambient Capabilities**: Systemd and modern container runtimes inject these two capabilities directly into unprivileged processes (`sentinel`), dropping all other superuser privileges (`CAP_SYS_ADMIN`, `CAP_DAC_OVERRIDE`, etc.).

### Windows Permission Model

On Windows systems, live packet capture is delegated to Wireshark's unprivileged helper `dumpcap.exe` or the Npcap driver:
- The Npcap installer provides the **"Restrict Npcap driver access to Administrators only"** option. If enabled, the user running Sentinel must belong to the local `Administrators` group or the dedicated `npcap` group.
- Sentinel's `start.cmd` launcher automatically locates `dumpcap.exe` under `C:\Program Files\Wireshark\dumpcap.exe` and coordinates tokenized coverage heartbeats with the backend.

---

## 2. Supported Deployment Modes

### Mode 1: Linux Daemon Deployment (`systemd`)

For dedicated Linux appliances (e.g. Raspberry Pi, Debian, Ubuntu, Rocky Linux, Arch Linux), Sentinel provides a native `systemd` service unit with strict process sandboxing.

#### Step 1: Build & Install Binary

```bash
# Build statically linked binary
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /usr/local/bin/sentinel ./cmd/sentinel
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /usr/local/bin/sentinel-prune ./cmd/sentinel-prune
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /usr/local/bin/report-summary ./cmd/report-summary
chmod 755 /usr/local/bin/sentinel /usr/local/bin/sentinel-prune /usr/local/bin/report-summary

# Build and copy frontend static assets
cd frontend
npm ci && npm run build
mkdir -p /usr/share/sentinel/web
cp -r dist/* /usr/share/sentinel/web/
chmod -R 755 /usr/share/sentinel/web
```

#### Step 2: Create Service User & File Hierarchy

```bash
# Create dedicated system group and user without login shell
useradd -r -s /usr/sbin/nologin -d /var/lib/sentinel -M sentinel

# Create configuration and state directories
mkdir -p /etc/sentinel /var/lib/sentinel /var/log/sentinel
chown -R sentinel:sentinel /var/lib/sentinel /var/log/sentinel
chmod 750 /var/lib/sentinel
```

#### Step 3: Grant File Capabilities

To allow the unprivileged `sentinel` user to bind raw capture sockets without running as root:

```bash
setcap cap_net_raw,cap_net_admin+eip /usr/local/bin/sentinel
```

#### Step 4: Install Systemd Unit & Environment Template

```bash
# Copy unit file and configuration
cp packaging/systemd/sentinel.service /etc/systemd/system/sentinel.service
cp packaging/systemd/sentinel.env /etc/sentinel/sentinel.env
chmod 640 /etc/sentinel/sentinel.env
chown root:sentinel /etc/sentinel/sentinel.env

# Reload systemd and start service
systemctl daemon-reload
systemctl enable sentinel
systemctl start sentinel
```

#### Step 5: Verify Service Status & Logs

```bash
systemctl status sentinel
journalctl -u sentinel -f
```

#### Systemd Security Sandboxing Reference

The provided `packaging/systemd/sentinel.service` implements defense-in-depth isolation:

| Directive | Purpose |
| :--- | :--- |
| `User=sentinel`, `Group=sentinel` | Runs as an isolated unprivileged service account. |
| `ProtectSystem=strict` | Mounts `/usr`, `/boot`, and `/etc` filesystem hierarchies read-only. |
| `ProtectHome=true` | Makes `/home`, `/root`, and `/run/user` completely inaccessible. |
| `PrivateTmp=true` | Isolates `/tmp` and `/var/tmp` in a private per-service mount namespace. |
| `CapabilityBoundingSet=CAP_NET_RAW CAP_NET_ADMIN` | Strips all kernel capabilities except network capture and administration. |
| `AmbientCapabilities=CAP_NET_RAW CAP_NET_ADMIN` | Elevates the unprivileged binary with capture permissions without SUID bits. |
| `NoNewPrivileges=true` | Disallows gaining new privileges via `execve` or `setuid` binaries. |
| `ProtectControlGroups=true` | Prevents modifying host cgroups. |
| `ProtectKernelModules=true` | Disallows loading or unloading Linux kernel modules. |
| `ProtectKernelTunables=true` | Restricts modifying `/proc/sys`, `/sys`, etc. |
| `MemoryDenyWriteExecute=true` | Disallows creating memory pages that are simultaneously writable and executable. |
| `StateDirectory=sentinel` | Automatically creates `/var/lib/sentinel` with correct ownership (`sentinel:sentinel`). |
| `ReadWritePaths=/var/lib/sentinel` | Confines disk writes strictly to Sentinel's data directory. |

---

### Mode 2: Containerized Deployment (Docker & Compose)

Sentinel provides an optimized multi-stage `Dockerfile` that packages both the statically compiled Go backend (`CGO_ENABLED=0`) and pre-built Vite React SPA into a minimal, rootless Alpine runtime image (~25MB total footprint).

#### Network Modes in Docker

| Scenario | Network Mode | Configuration | Rationale |
| :--- | :--- | :--- | :--- |
| **Router NetFlow Exporter** | Bridge (Port Mapping) | `ports: ["8080:8080", "2055:2055/udp"]` | Edge routers forward UDP NetFlow datagrams to Sentinel's exposed port. No host network access required. |
| **Host Interface Capture** | Host Networking | `network_mode: host` | Sentinel inspects host interfaces directly without Docker bridge NAT or MAC translation. Required for live interface packet capture. |

#### Quickstart with Docker Compose

1. **Verify `docker-compose.yml` configuration:**
   ```yaml
   services:
     sentinel:
       build:
         context: .\n         
       dockerfile: Dockerfile
       image: project-sentinel:latest
       container_name: sentinel
       restart: unless-stopped
       ports:
         - "8080:8080"
         - "2055:2055/udp"
       cap_add:
         - NET_RAW
         - NET_ADMIN
       environment:
         - SENTINEL_ENV=production
         - SENTINEL_PORT=8080
         - SENTINEL_DATABASE_PATH=/data/sentinel.db
         - SENTINEL_STATIC_DIR=/app/web
         - SENTINEL_COLLECTOR_SOURCE=netflow
         - SENTINEL_NETFLOW_LISTEN_ADDR=:2055
         - SENTINEL_RETENTION_DAYS=30
         - SENTINEL_RETENTION_INTERVAL=24h
       volumes:
         - sentinel-data:/data
   ```

2. **Launch Sentinel:**
   ```bash
   docker compose up -d --build
   ```

3. **Verify container health and logs:**
   ```bash
   docker compose ps
   docker compose logs -f sentinel
   curl -s http://localhost:8080/api/health | jq .
   ```

---

### Mode 3: Windows Desktop Launcher

On Windows workstations, `start.cmd` provides a single-command operator workflow:

```powershell
.\start.cmd
```

- Automatically discovers the primary network adapter.
- Starts `dumpcap.exe` into an isolated run folder under `.sentinel/`.
- Builds and starts the shared account portal, website, and collector at `http://127.0.0.1:8083/`.
- On first use, sign in on the host computer; the launcher connects your owned workspace automatically. Later launches reconnect independently of browser sign-in.
- Retains accounts and workspace settings in `.sentinel/live/portal/`, with one owner collection under `.sentinel/`. Real and demo modes keep independent accounts and collection databases.
- Pressing `Ctrl+C` terminates all child processes cleanly without leaving orphaned background sniffers.
- For an isolated offline simulation without packet capture:
  ```powershell
  .\start.cmd --demo-seed
  ```

---

### Mode 4: Raspberry Pi Edge Appliance

For low-power headless Raspberry Pi 4/5 appliances connected to managed switch SPAN/mirror ports or network TAPs:
- Refer to the dedicated [Edge Appliance Deployment Guide](edge-deployment.md).
- Covers 64-bit OS requirements, containerized NetFlow / PCAP modes, and the autonomous Edge Capture Supervisor (`SENTINEL_CAPTURE_SUPERVISOR=true`) which synthesizes authenticated coverage heartbeats.

---

## 3. API Access Control & Token Authentication

Sentinel includes a lightweight, secure bearer token authentication mechanism to protect REST API endpoints against unauthorized access:

### Configuration

Enable token authentication by setting:

```bash
SENTINEL_AUTH_ENABLED=true
SENTINEL_AUTH_TOKEN="your-secure-random-token-here"
SENTINEL_AUTH_REQUIRE_READ=true
```

- `SENTINEL_AUTH_ENABLED`: When `true`, enforces authentication. When `false`, requests proceed unauthenticated.
- `SENTINEL_AUTH_TOKEN`: The shared secret bearer token. Minimum recommended length is 32 alphanumeric characters.
- `SENTINEL_AUTH_REQUIRE_READ`:
  - When `false` (default): State mutations (`PATCH /api/changes/*`, `POST /api/live/learning/*`, `POST /api/reset`) require authentication, while read endpoints (`GET /api/*`) remain accessible.
  - When `true`: All endpoints (both read and write) require valid bearer authentication, except `GET /api/health` which remains unauthenticated for external health monitors.

### Request Authorization Header

Clients must provide the token in the standard HTTP `Authorization` header:

```http
Authorization: Bearer your-secure-random-token-here
```

Example `curl` request:
```bash
curl -H "Authorization: Bearer your-secure-random-token-here" http://localhost:8080/api/devices
```

Example PowerShell request:
```powershell
$headers = @{ Authorization = "Bearer your-secure-random-token-here" }
Invoke-RestMethod -Uri "http://localhost:8080/api/devices" -Headers $headers
```

### Frontend Token Integration

1. Open the Web Dashboard.
2. Navigate to **Settings** > **API Authentication**.
3. Enter your secret bearer token and click **Save Token**.
4. The token is securely stored in your browser's `localStorage` and automatically attached to all subsequent API requests.
5. If the token is invalid or missing when `SENTINEL_AUTH_REQUIRE_READ=true` is enabled, the UI displays an authentication prompt rather than failing silently.

### Telemetry & Diagnostics Sanitization

The system diagnostics endpoint (`GET /api/health/diagnostics`) reports operational metrics such as buffer occupancy, SQLite row counts, and webhook delivery status.

**Security Guarantee**: All sensitive parameters are strictly sanitized:
- `SENTINEL_AUTH_TOKEN` is never returned.
- `SENTINEL_LLM_API_KEY` is completely omitted.
- Outbound webhook URLs (`SENTINEL_ALERT_WEBHOOK_URL`, `SENTINEL_DIGEST_WEBHOOK_URL`) are masked (e.g. `https://discord.com/api/webhooks/1234.../*****`).
- Server file paths are stripped or normalized to prevent filesystem enumeration.

---

## 4. Data Retention Schedules & Maintenance

High-throughput continuous capture generates large volumes of raw network observations. Sentinel prevents unbounded database growth via configurable automatic pruning.

### Retention Configuration

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `SENTINEL_RETENTION_DAYS` | `30` | Number of days to retain raw observation records. Setting to `0` disables pruning entirely. |
| `SENTINEL_RETENTION_INTERVAL` | `24h` | Cadence for recurring background retention pruning cycles. Pruning also runs once on startup. |

### Retention Boundaries: What is Pruned vs. Retained

To preserve historical context and compliance integrity, pruning operates with strict data boundaries:

- **Pruned**: Raw records in the `observations` table whose timestamps are older than `now() - SENTINEL_RETENTION_DAYS`.
- **Permanently Retained**:
  1. **Behavioral Baselines & Versions**: All learned baseline profiles, statistical metrics (median, P95, MAD), and version history are never pruned.
  2. **Findings & Embedded Evidence**: All detected anomaly findings, along with their embedded evidentiary observation snapshots, are permanently retained.
  3. **Analyst Notes & Review Decisions**: All triage history, review statuses (`reviewing`, `explained`, `dismissed`), timestamps, and analyst notes remain intact.
  4. **Device Identities & Discovered Metadata**: Discovered MAC addresses, advertised hostnames, IP history, and vendor classifications are preserved.

### Manual Pruning via `cmd/sentinel-prune`

Operators can inspect or manually prune databases using the standalone CLI tool `cmd/sentinel-prune`:

#### Preview Mode (Dry-Run)
Inspect how many observations would be deleted without modifying the database:

```bash
go run ./cmd/sentinel-prune -database /var/lib/sentinel/sentinel.db -days 30
```

Output:
```json
{"deleted":0,"eligible":14250,"cutoff":"2026-09-12T00:00:00Z","dryRun":true}
```

#### Apply Mode (Execute Deletion)
Delete eligible observations in bounded transactions (default: 1,000 rows per transaction):

```bash
go run ./cmd/sentinel-prune -database /var/lib/sentinel/sentinel.db -days 30 -apply -batch 1000
```

Output:
```json
{"deleted":14250,"eligible":14250,"cutoff":"2026-09-12T00:00:00Z","dryRun":false}
```

---

## 5. Operational Webhooks & Scheduled Digests

### Real-Time Anomaly Alert Webhook

Sentinel dispatches real-time alerts when behavioral changes meet or exceed the configured risk threshold.

#### Configuration

```bash
SENTINEL_ALERT_WEBHOOK_URL="https://discord.com/api/webhooks/1234567890/abcdef..."
SENTINEL_ALERT_MIN_RISK="medium"   # low, medium, high, critical
SENTINEL_ALERT_COOLDOWN="1h"       # suppress repeat notifications
SENTINEL_ALERT_TIMEOUT="5s"        # HTTP POST timeout
```

#### Deduplication & Severity Escalation Policy

1. **Cooldown Window (`SENTINEL_ALERT_COOLDOWN`)**: Repeated detection of the same finding across successive detection cycles is suppressed for 1 hour by default to eliminate alert fatigue.
2. **Escalation Bypass**: If a finding's severity escalates (e.g. from `medium` to `high` due to an increased volume multiplier), cooldown is immediately bypassed, and an updated alert is dispatched.
3. **Status Reopening Bypass**: If a previously reviewed finding (`explained` or `dismissed`) is reopened to `detected`, a new alert is dispatched immediately.
4. **Non-Blocking Resilience**: Webhook HTTP requests execute asynchronously with a strict 5-second timeout. Webhook failures or slow networks never block the core detection engine.

#### Payload Compatibility
The alert payload is compatible with generic webhooks, Slack incoming webhooks, and Discord webhook channels:

```json
{
  "timestamp": "2026-10-12T15:04:05Z",
  "id": "change-9f8b2c1a",
  "deviceId": "workstation-10",
  "rule": "volume-spike",
  "risk": "high",
  "summary": "Workstation-10 transmitted 45.2 MB (baseline P95: 1.2 MB)",
  "evidence": ["Byte volume exceeded 37.6x historical median"],
  "text": "[Project Sentinel] HIGH Alert: Workstation-10 - volume-spike",
  "content": "[Project Sentinel] HIGH Alert: Workstation-10 - volume-spike"
}
```

---

### Scheduled Executive HTML Digest

In addition to real-time alerts, Sentinel can dispatch a comprehensive weekly HTML executive digest summarizing network health, inventory changes, and unresolved findings.

#### Configuration

```bash
SENTINEL_DIGEST_WEBHOOK_URL="https://your-incident-receiver.example.com/digest"
SENTINEL_DIGEST_INTERVAL="168h"    # 7 days (default)
```

#### Digest Delivery Characteristics
- **Self-Contained Report**: The payload includes `{id, summary, html}` where `html` is a standalone, printable HTML document with embedded CSS charts and review notes.
- **Idempotency & Retries**: Requests carry a stable `Idempotency-Key` header. If delivery fails (HTTP non-2xx or timeout), Sentinel retries after 15 minutes without duplicating subsequent weekly deliveries.
- **Schedule Persistence**: The next scheduled delivery timestamp is persisted in SQLite across service restarts.

---

## 6. Storage Persistence & SQLite Maintenance

Sentinel persists observations, baselines, findings, and device identities in a single SQLite database file.

### Write-Ahead Logging (`WAL`) Mode

Sentinel automatically enables `WAL` mode (`PRAGMA journal_mode=WAL;`) and normal synchronous writes (`PRAGMA synchronous=NORMAL;`):
- **Concurrent Readers & Writers**: Background packet flushes and detection cycles write to the database without blocking frontend API queries.
- **Shared Memory**: SQLite creates auxiliary files alongside the database: `sentinel.db-wal` (write-ahead log) and `sentinel.db-shm` (shared memory index).
- **Filesystem Requirements**: The database must reside on a local POSIX or NTFS filesystem supporting shared memory locks. **Avoid NFS v3 or CIFS/SMB shares with broken POSIX byte-range locking.**

### Freelist Page Reuse & Compaction

When raw observations are deleted via `sentinel-prune`:
- SQLite retains the freed disk pages in its internal **freelist** and reuses them for new incoming packet observations.
- The physical `.db` file size on disk may not immediately shrink after pruning. This is standard SQLite behavior and prevents filesystem fragmentation.
- To physically shrink the database file during a planned maintenance window:
  ```bash
  sqlite3 /var/lib/sentinel/sentinel.db "VACUUM;"
  ```

### Safe Online Backup Procedures

Because SQLite operates in WAL mode, you can safely create hot backups while Sentinel is running:

#### Method 1: Using the SQLite Online Backup API (Recommended)
```bash
sqlite3 /var/lib/sentinel/sentinel.db ".backup /var/backups/sentinel/backup-$(date +%Y%m%d).db"
```

#### Method 2: Safe Snapshot Copy
If copying files directly, ensure you copy the main database alongside its WAL and SHM files:
```bash
# Freeze WAL checkpointing momentarily or copy all three files:
cp /var/lib/sentinel/sentinel.db /var/backups/sentinel/
cp /var/lib/sentinel/sentinel.db-wal /var/backups/sentinel/ 2>/dev/null || true
cp /var/lib/sentinel/sentinel.db-shm /var/backups/sentinel/ 2>/dev/null || true
```

---

## 7. Environment Configuration Reference

| Variable | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `SENTINEL_SERVICE_NAME` | string | `sentinel` | Service identifier reported in health status. |
| `SENTINEL_ENV` | string | `development` | Deployment environment label (`production`, `development`, `staging`). |
| `SENTINEL_PORT` | int | `8080` | Port for the HTTP REST API and web dashboard. |
| `SENTINEL_TIMEOUT` | duration | `5s` | Global request and graceful shutdown timeout. |
| `SENTINEL_DATABASE_PATH` | string | `""` (in-memory) | Filepath to persistent SQLite database (e.g. `/var/lib/sentinel/sentinel.db`). |
| `SENTINEL_STATIC_DIR` | string | `""` | Filepath to pre-built Vite SPA static assets (e.g. `/usr/share/sentinel/web`). |
| `SENTINEL_ANALYSIS_INTERVAL` | duration | `0` (disabled) | Scheduled background behavioral detection interval (e.g. `60s`, `5m`). |
| `SENTINEL_COLLECTOR_SOURCE` | string | `none` | Ingestion source: `netflow`, `pcap`, `flow`, `fixture`, or `none`. |
| `SENTINEL_NETFLOW_LISTEN_ADDR` | string | `""` | UDP listen address for NetFlow v5 (e.g. `:2055` or `0.0.0.0:2055`). |
| `SENTINEL_NETFLOW_EXPORTER_IP` | string | `""` | Optional IPv4 filter restricting NetFlow datagrams to a specific exporter IP. |
| `SENTINEL_STREAM_FLUSH_INTERVAL`| duration | `10s` | Buffer flush interval aggregating raw packets into observations. |
| `SENTINEL_PCAP_PATH` | string | `""` | Filepath to PCAP capture file or named pipe/FIFO. |
| `SENTINEL_PCAP_STREAM` | bool | `false` | When true, continuously tails the growing PCAP capture file. |
| `SENTINEL_CAPTURE_SUPERVISOR` | bool | `false` | Enables autonomous Linux edge capture supervisor and heartbeat synthesis. |
| `SENTINEL_FLOW_PATH` | string | `""` | Filepath to static flow log file (CSV, JSON lines, or NetFlow v5). |
| `SENTINEL_FLOW_FORMAT` | string | `auto` | Flow file format (`auto`, `json`, `csv`, `netflow5`). |
| `SENTINEL_RETENTION_DAYS` | int | `30` | Days to retain raw observations (`0` disables pruning). |
| `SENTINEL_RETENTION_INTERVAL` | duration | `24h` | Interval between background data retention pruning sweeps. |
| `SENTINEL_AUTH_ENABLED` | bool | `false` | Enables bearer token authentication across API endpoints. |
| `SENTINEL_AUTH_TOKEN` | string | `""` | Shared secret bearer token required for authenticated API requests. |
| `SENTINEL_AUTH_REQUIRE_READ` | bool | `false` | When true, enforces token authentication on read endpoints as well as mutations. |
| `SENTINEL_ALERT_WEBHOOK_URL` | string | `""` | Destination webhook URL for real-time anomaly alerts. |
| `SENTINEL_ALERT_MIN_RISK` | string | `medium` | Minimum risk severity triggering webhooks (`low`, `medium`, `high`, `critical`). |
| `SENTINEL_ALERT_TIMEOUT` | duration | `5s` | HTTP request timeout for webhook delivery. |
| `SENTINEL_ALERT_COOLDOWN` | duration | `1h` | Suppression cooldown per device/rule preventing alert fatigue. |
| `SENTINEL_DIGEST_WEBHOOK_URL` | string | `""` | Destination webhook URL for scheduled executive HTML digests. |
| `SENTINEL_DIGEST_INTERVAL` | duration | `168h` | Schedule interval between automated executive digest deliveries. |
| `SENTINEL_LLM_ENDPOINT` | string | `""` | OpenAI-compatible endpoint URL for LLM behavioral explainer. |
| `SENTINEL_LLM_MODEL` | string | `""` | Model identifier (e.g. `gemini-3.5-flash-lite`). |
| `SENTINEL_LLM_API_KEY` | string | `""` | API authentication key for LLM explanation queries. |
| `SENTINEL_LLM_TIMEOUT` | duration | `2s` | Timeout for AI explanation queries before falling back to local reasoning. |
| `SENTINEL_CORS_ORIGINS` | string | `http://localhost:5173,...` | Comma-separated list of allowed CORS origins for browser API clients. |


## Shared portal SMTP email delivery

The account portal provides workspace-specific email settings, finding alerts, grouped
digests and audit attachments. See [Email delivery](email-delivery.md) for sender setup,
recipient identities, delivery states, limits and controlled mailbox verification.
The legacy collector webhook settings remain a separate channel.
