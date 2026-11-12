# Project Sentinel - Deployment & Operations Guide

This guide details deployment options, security sandboxing, permission models, and operational procedures for running Project Sentinel across production Linux servers, containerized environments, and Windows workstations.

---

## 1. Architecture & Network Privilege Model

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

Historically, packet sniffers and promiscuous capture tools required full `root` (UID 0) execution. Sentinel explicitly rejects running as root in production:

1. **`CAP_NET_RAW`**: Permits binding to raw sockets, packet sockets, and receiving datagrams directly from network device drivers (e.g. for promiscuous listening or custom packet headers).
2. **`CAP_NET_ADMIN`**: Enables querying network interface flags, promiscuous mode state, interface indexing, and active ARP/routing neighbors for local LAN discovery.
3. **Ambient Capabilities**: Systemd and modern container runtimes inject these two capabilities directly into unprivileged processes (`sentinel`), dropping all other superuser privileges (`CAP_SYS_ADMIN`, `CAP_DAC_OVERRIDE`, etc.).

### Windows Permission Model

On Windows systems, live packet capture is delegated to Wireshark's unprivileged helper `dumpcap.exe` or Npcap driver:
- Npcap installer provides the **"Restrict Npcap driver access to Administrators only"** option. If enabled, the user running Sentinel must belong to the local `Administrators` group or the dedicated `npcap` group.
- Sentinel's `start.cmd` launcher automatically locates `dumpcap.exe` in `C:\Program Files\Wireshark\dumpcap.exe` and coordinates tokenized coverage heartbeats with the backend.

---

## 2. Containerized Deployment (Docker & Compose)

Sentinel provides an optimized multi-stage `Dockerfile` that packages both the statically compiled Go backend (`CGO_ENABLED=0`) and pre-built Vite React SPA into a minimal, rootless Alpine runtime image (~25MB total footprint).

### Network Modes in Docker

When deploying via Docker or Docker Compose, choose the network mode that matches your collection architecture:

| Scenario | Network Mode | Configuration | Rationale |
| :--- | :--- | :--- | :--- |
| **Router NetFlow Exporter** | Bridge (Port Mapping) | `ports: ["8080:8080", "2055:2055/udp"]` | Edge routers forward UDP NetFlow/IPFIX datagrams to Sentinel's exposed port. No host network access required. |
| **Host Interface Capture** | Host Networking | `network_mode: host` | Sentinel inspects host interfaces directly without Docker bridge NAT or MAC translation. Required for live interface packet capture. |

### Quickstart with Docker Compose

1. **Verify `docker-compose.yml` configuration:**
   ```yaml
   services:
     sentinel:
       build:
         context: .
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

4. **Access the Web Dashboard:**
   Navigate to `http://<server-ip>:8080/` in any modern web browser.

---

## 3. Linux Daemon Deployment (`systemd`)

For dedicated Linux appliances (e.g. Raspberry Pi, Debian, Ubuntu, Rocky Linux, Arch Linux), Sentinel provides a native `systemd` service unit with strict process sandboxing.

### Step 1: Build & Install Binary

```bash
# Build statically linked binary
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /usr/local/bin/sentinel ./cmd/sentinel
chmod 755 /usr/local/bin/sentinel

# Build and copy frontend static assets
cd frontend
npm ci && npm run build
mkdir -p /usr/share/sentinel/web
cp -r dist/* /usr/share/sentinel/web/
chmod -R 755 /usr/share/sentinel/web
```

### Step 2: Create Service User & File Hierarchy

```bash
# Create dedicated system group and user without login shell
useradd -r -s /usr/sbin/nologin -d /var/lib/sentinel -M sentinel

# Create configuration and state directories
mkdir -p /etc/sentinel /var/lib/sentinel /var/log/sentinel
chown -R sentinel:sentinel /var/lib/sentinel /var/log/sentinel
chmod 750 /var/lib/sentinel
```

### Step 3: Grant File Capabilities

To allow the unprivileged `sentinel` user to bind raw capture sockets without running as root:

```bash
setcap cap_net_raw,cap_net_admin+eip /usr/local/bin/sentinel
```

### Step 4: Install Systemd Unit & Environment Template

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

### Step 5: Verify Service Status & Logs

```bash
systemctl status sentinel
journalctl -u sentinel -f
```

---

## 4. Systemd Security Sandboxing Reference

The provided `packaging/systemd/sentinel.service` implements defense-in-depth isolation:

| Directive | Purpose |
| :--- | :--- |
| `User=sentinel`, `Group=sentinel` | Runs as an isolated unprivileged service account. |
| `ProtectSystem=strict` | Mounts entire `/usr`, `/boot`, and `/etc` filesystem hierarchies read-only. |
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

## 5. Storage Persistence & SQLite WAL Mode

Sentinel stores observation aggregates, trained baseline profiles, behavioral findings, and device identities in SQLite:

- **Directory Creation**: Ensure parent directory exists and is writable by the service user (e.g. `/data` in containers, `/var/lib/sentinel` under systemd).
- **WAL Mode**: SQLite runs in Write-Ahead Logging (`WAL`) mode for concurrent readers and writer stability. Ensure the filesystem supports shared locks (`shm`) and does not use network shares with broken POSIX locks (avoid NFS v3).
- **Database Backup**: Hot backups can be performed safely via SQLite backup APIs or by snapshotting the `.db` file alongside its `-wal` file.

---

## 6. Environment Configuration Reference

Sentinel is configured via `SENTINEL_*` environment variables:

| Variable | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `SENTINEL_ENV` | string | `development` | Deployment environment label (`production`, `development`, `staging`). |
| `SENTINEL_PORT` | int | `8080` | Port for the HTTP API and static dashboard interface. |
| `SENTINEL_TIMEOUT` | duration | `5s` | Global request and graceful shutdown timeout. |
| `SENTINEL_DATABASE_PATH` | string | `""` (in-memory) | Filepath to persistent SQLite database (e.g. `/data/sentinel.db`). |
| `SENTINEL_STATIC_DIR` | string | `""` | Filepath to pre-built Vite SPA static assets (e.g. `/app/web`). |
| `SENTINEL_ANALYSIS_INTERVAL` | duration | `0` (disabled) | Scheduled background behavioral detection interval (e.g. `60s`). |
| `SENTINEL_COLLECTOR_SOURCE` | string | `none` | Ingestion source: `netflow`, `pcap`, `flow`, `fixture`, or `none`. |
| `SENTINEL_NETFLOW_LISTEN_ADDR` | string | `""` | UDP listen address for NetFlow v5 (e.g. `:2055` or `0.0.0.0:2055`). |
| `SENTINEL_STREAM_FLUSH_INTERVAL`| duration | `10s` | Buffer flush interval aggregating raw streaming packets into observations. |
| `SENTINEL_PCAP_PATH` | string | `""` | Filepath to PCAP capture file. |
| `SENTINEL_PCAP_STREAM` | bool | `false` | When true, continuously tails the growing PCAP file. |
| `SENTINEL_FLOW_PATH` | string | `""` | Filepath to static flow log file (CSV, JSON lines, or NetFlow v5). |
| `SENTINEL_FLOW_FORMAT` | string | `auto` | Flow file format (`auto`, `json`, `csv`, `netflow5`). |
| `SENTINEL_ALERT_WEBHOOK_URL` | string | `""` | Destination webhook URL for real-time finding notifications. |
| `SENTINEL_ALERT_MIN_RISK` | string | `medium` | Minimum risk severity triggering webhooks (`low`, `medium`, `high`, `critical`). |
| `SENTINEL_ALERT_TIMEOUT` | duration | `5s` | HTTP request timeout for webhook delivery. |
| `SENTINEL_ALERT_COOLDOWN` | duration | `1h` | Suppression cooldown per device/rule combination preventing alert spam. |
| `SENTINEL_LLM_ENDPOINT` | string | `""` | Endpoint URL for LLM behavioral explainer (OpenAI-compatible format). |
| `SENTINEL_LLM_MODEL` | string | `""` | Model identifier (e.g. `gemini-2.5-flash`). |
| `SENTINEL_LLM_API_KEY` | string | `""` | API authentication key for LLM queries. |
| `SENTINEL_LLM_TIMEOUT` | duration | `2s` | Timeout for AI explanation queries before falling back to local reasoning. |
| `SENTINEL_CORS_ORIGINS` | string | `http://localhost:5173,...` | Comma-separated list of allowed CORS origins for browser API clients. |


## ARM64 edge appliances (W7-06)

Use [the edge deployment guide](edge-deployment.md) for tested multi-platform
packaging, authenticated receiver/file-feed templates, SPAN/TAP acceptance and
precise live-capture/learning limitations. Container host networking alone does
not capture packets, and the image does not include dumpcap.
