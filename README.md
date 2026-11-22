# Project Sentinel

Project Sentinel is a Go-based small-network monitoring and behavioral analysis platform. Its goal is to help operators answer: **what changed on this network, and is there enough evidence to investigate?**

The project focuses on **passive metadata and statistical behavioral profiling** rather than encrypted payload inspection (DPI). It is not intended to replace Wireshark, Zabbix, ntopng, an IDS, or a SIEM. Sentinel's core value is comparing current network observations against historical baselines and surfacing actionable, evidence-backed behavioral deviations.

---

## Supported Deployment Modes (Week 8)

Sentinel supports four verified operational deployment modes tailored for workstations, appliances, and containerized infrastructure:

| Mode | Environment | Primary Capture Method | Typical Use Case |
| :--- | :--- | :--- | :--- |
| **1. Windows Desktop Launcher** | Windows 10/11 Workstation | Npcap / Wireshark `dumpcap.exe` streaming tail | Operator workstation monitoring and local network triage (`.\start.cmd`). Includes turnkey offline simulation mode (`.\start.cmd --demo-seed`). |
| **2. Linux Systemd Service** | Dedicated Linux Server / Appliance (Debian, Ubuntu, Arch, RHEL) | Ambient capabilities (`CAP_NET_RAW`, `CAP_NET_ADMIN`), `dumpcap` or NetFlow v5 | Headless 24/7 background appliance service with strict sandbox isolation (`packaging/systemd/sentinel.service`). |
| **3. Docker & Compose** | Containerized Host (Linux AMD64 / ARM64) | Bridge port mapping (NetFlow UDP) or host networking (PCAP) | Portable, rootless microservice deployment (~25MB Alpine image) with durable volume persistence. |
| **4. Raspberry Pi Edge Appliance** | 64-bit Raspberry Pi OS / Small-Office Edge Appliance | Managed switch SPAN/mirror port, network TAP, or edge capture supervisor | Dedicated low-power network sentry with authenticated heartbeat supervision (`docs/edge-deployment.md`). |

---

## Core Capabilities & Architecture

1. **Continuous Passive Metadata Ingestion**: Aggregates network metadata into a bounded, thread-safe memory buffer (`collect.StreamingBuffer`, 10,000 conversation capacity) via live PCAP file tailing (`dumpcap`/`tcpdump`) or NetFlow v5 UDP daemon (`:2055`).
2. **Deterministic Behavioral Profiling**: Computes non-parametric baseline metrics (median, 95th percentile, median absolute deviation [MAD], and active UTC intervals) over covered measurement windows.
3. **Four Canonical Anomaly Rules**:
   - **Volume Spike**: Significant deviation from historical P95 byte and connection rates.
   - **New Destination**: Monitored device contacting an unprofiled external IP/domain.
   - **New Device**: Unrecognized MAC or IP appearing on the local subnet.
   - **Timing Deviation**: Device activity outside established recurring UTC operational schedules.
4. **Reversible Baseline Drift Proposals**: Detects persistent behavioral changes across 3 consecutive covered hours and proposes reviewed baseline updates without erasing historical profiles.
5. **Decoupled AI Investigation Explanations**: Integrates an optional LLM explainer (e.g. Gemini 3.5 Flash-Lite) to summarize recorded finding evidence in natural language, backed by a deterministic local template fallback when offline.
6. **Operational Alerting & Scheduled Audits**: Real-time webhook notifications (Slack/Discord/generic JSON) with 1-hour deduplication cooldowns, plus scheduled weekly HTML executive digests (`SENTINEL_DIGEST_WEBHOOK_URL`).
7. **Automated SQLite Maintenance**: 30-day default raw observation retention (`cmd/sentinel-prune`), WAL mode concurrency, and diagnostic telemetry masking.
8. **High-Integrity Web UI**: Automatic 1-second clock updates, local network multi-adapter grouping, discovery vs capture coverage indicators, and bulk baseline approvals.

---

## Quickstart

**Setting up another computer?** Start with the [complete Windows setup guide](docs/windows-setup.md).
It covers prerequisites, the existing Sentinel sender versus your own Gmail sender,
manager email preferences, DuckDNS registration and browser-trusted HTTPS on a private LAN.
The original computer's sender and HTTPS are already configured; pulling Git does
not transfer their private credentials to another installation.

### 1. Windows Turnkey Desktop Launcher (Live Capture)

Prerequisites: Go 1.26 (as declared in `go.mod`), Node.js 20.19+ or 22.12+ (including Node 24), and [Wireshark](https://www.wireshark.org/) with Npcap.

```powershell
.\start.cmd
```

The launcher builds and starts the shared account portal, website, and local collector, detects your active adapter, and opens HTTPS on your detected private LAN IP by default. Without DuckDNS configuration, it generates a local certificate: trust the generated local CA on each client to avoid browser warnings. DuckDNS is optional. If LAN sharing is disabled or no suitable LAN adapter exists, it opens `http://127.0.0.1:8083/`. See [first launch on another computer](docs/collector-portal.md#first-launch-on-another-computer). On first use, sign in and the launcher automatically connects your owned workspace. No collector setup form or key entry is needed. Subsequent launches reconnect automatically. Browser sign-out does not stop collection; Ctrl+C in the launch terminal stops both services. Capture files and logs remain under `.sentinel/`.

### 2. Isolated Presentation Simulation (`--demo-seed`)

To demonstrate Sentinel without capturing real network traffic:

```powershell
.\start.cmd --demo-seed
```

Real and demo launches have **separate account databases, network records, collector credentials, and email preferences**. Demo storage is under `.sentinel/demo/`; real-mode paths stay unchanged. Each account has one owner workspace within its portal, plus invited workspaces. The demo includes John Manager (`john@clinic.com`) and Bob IT (`tech@clinic.test`); generated demo-only passwords are in `.sentinel/demo/portal/demo-accounts.json`. Nine clinic devices arrive at slowing intervals, then keep sending synthetic observations through the real learning and detection pipeline. No profiles, invitations, findings, reviews, or delivery outcomes are prepared. Restarting preserves that mode's data. Use `.\start.cmd --demo-seed --reset-demo` to archive and restart the whole demo. The operator configures the shared automated sender once; managers configure real test inboxes in the demo before demonstrating emails. See the [clinic demo walkthrough](docs/demo-script.md) and [collector and portal guide](docs/collector-portal.md). The separate legacy `--clinic` scenario remains available.

### 3. Docker Compose

```bash
docker compose up -d --build
curl -s http://localhost:8080/api/health | jq .
```

Access the dashboard at `http://localhost:8080/`. See [deployment operations](docs/deployment.md) for configuration.

---

## Architecture and Milestones

- **Week 1**: Domain models (`core.Observation`, `core.BehavioralChange`), in-memory stores, health checks, and fixture replay adapter.
- **Week 2**: Observation ingestion pipeline (`ingest.Service`), statistical feature extraction (`baseline.ExtractFeatures`), baseline modeling (`baseline.Build`), SQLite persistence (`store.SQLiteObservationStore`, `store.SQLiteBaselineStore`), multi-rule change detector (`detect.Detector`), and controlled evaluation runner (`cmd/evaluate`).
- **Week 3**: REST API for observations, baselines, devices, and changes; review triage endpoints; React/Vite dashboard integration; and live network collection adapters.
- **Week 4**: Local PCAP import CLI (`cmd/import-pcap`), configurable collector sources, durable findings persistence, historical baseline training CLI (`cmd/train-baseline`), replay deduplication, and release smoke checks.
- **Week 5**: Multi-day behavioral benchmark runner (`cmd/evaluate-benchmark`), analyst investigation notes, operational alert webhook dispatcher (`internal/alert`), decoupled AI explanation with local template fallback, and continuous streaming collection (`collect.StreamingPacketCollector`, `collect.NetFlowListener`).
- **Week 6**: Automated data retention and pruning (`cmd/sentinel-prune`, `SENTINEL_RETENTION_DAYS`), operational diagnostics endpoint (`GET /api/health/diagnostics`), token authentication (`SENTINEL_AUTH_TOKEN`, `SENTINEL_AUTH_REQUIRE_READ`), and unified verification.
- **Week 7**: Printable HTML audit reports (`cmd/report-summary`, `GET /api/reports/summary?format=html`), scheduled weekly digests (`SENTINEL_DIGEST_WEBHOOK_URL`), multi-platform container packaging (`scripts/check-edge.ps1`), Raspberry Pi edge deployment guide (`docs/edge-deployment.md`), and behavioral drift re-learning.
- **Week 8**: Final release verification (`scripts/check-release-week8.ps1`), deterministic defense presentation seeder (`cmd/sentinel-demo-seed`, `.\start.cmd --demo-seed`), Linux edge capture supervisor (`internal/collect/supervisor.go`), end-to-end authenticated streaming integration harness (`internal/app/e2e_workflow_test.go`), live monitoring integrity (automatic 1s UI clock updates, multi-adapter local computer grouping, discovery-to-capture transition, sanitized telemetry).

---

## Repository Layout & CLI Utilities

| Path | Purpose |
| :--- | :--- |
| `cmd/sentinel` | Primary application daemon, streaming engine, and HTTP REST server. |
| `cmd/sentinel-demo-seed` | Deterministic defense demonstration database generator for offline evaluation. |
| `cmd/sentinel-prune` | Data retention maintenance CLI for previewing and deleting expired raw observations. |
| `cmd/report-summary` | Executive audit export tool generating standalone HTML, Markdown, or JSON reports. |
| `cmd/import-pcap` | Batch PCAP capture import utility mapping network traffic into observation storage. |
| `cmd/train-baseline` | Historical baseline training CLI computing statistical profiles from stored observations. |
| `cmd/evaluate` | Controlled scenario detector evaluation runner scoring detection accuracy. |
| `cmd/evaluate-benchmark` | Multi-day comparative benchmark runner measuring detection rates and scaling. |
| `internal/alert` | Operational alert dispatcher with risk filtering, cooldown deduplication, and webhooks. |
| `internal/app` | Application wiring connecting ingestion, stores, baselines, detection, and HTTP handlers. |
| `internal/baseline` | Statistical feature extraction, baseline modeling, and profile storage contracts. |
| `internal/collect` | Streaming packet collector, NetFlow v5 UDP listener, edge supervisor, and parsers. |
| `internal/config` | Environment-backed configuration loading and validation (`SENTINEL_*`). |
| `internal/core` | Core domain types: observations, baselines, changes, device identities, and interfaces. |
| `internal/detect` | Multi-rule anomaly detector evaluating volume, destinations, devices, and timing. |
| `internal/discovery` | Active local network discovery engine, identity classification, and ARP/DNS probing. |
| `internal/httpapi` | REST API routes, triage handlers, diagnostic telemetry, and HTTP lifecycle. |
| `internal/learning` | Live baseline learning service, coverage heartbeats, and reversible drift proposals. |
| `internal/store` | SQLite implementations for observations, baselines, findings, and device identities. |
| `frontend/` | React 18, TypeScript, and Vite single-page web dashboard. |
| `packaging/` | Systemd service unit, environment template, and Docker Compose configurations. |
| `scripts/` | Automated release verification, edge packaging, live monitoring, and evidence scripts. |

---

## Comprehensive Configuration Reference

Sentinel is configured via `SENTINEL_*` environment variables:

| Variable | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `SENTINEL_SERVICE_NAME` | string | `sentinel` | Service identifier reported in health status. |
| `SENTINEL_ENV` | string | `development` | Environment label (`development`, `production`, `staging`). |
| `SENTINEL_PORT` | int | `8080` | HTTP REST API and web dashboard listening port. |
| `SENTINEL_TIMEOUT` | duration | `5s` | Global HTTP request, handler, and graceful shutdown deadline. |
| `SENTINEL_ANALYSIS_INTERVAL` | duration | `0` (disabled) | Cadence for recurring background behavioral detection cycles. |
| `SENTINEL_CORS_ORIGINS` | string | `http://localhost:5173,...` | Comma-separated list of allowed browser origins for CORS. |
| `SENTINEL_DATABASE_PATH` | string | `""` (in-memory) | Filepath to SQLite database file (e.g. `sentinel.db`). |
| `SENTINEL_STATIC_DIR` | string | `""` | Optional filesystem directory to serve pre-built frontend static assets. |
| `SENTINEL_COLLECTOR_SOURCE` | string | `none` (inferred) | Ingestion collector: `pcap`, `netflow`, `flow`, `fixture`, or `none`. |
| `SENTINEL_PCAP_PATH` | string | `""` | Filepath or named pipe/FIFO to PCAP capture file. |
| `SENTINEL_PCAP_STREAM` | bool | `false` | Enable live streaming tail mode for growing PCAP captures. |
| `SENTINEL_NETFLOW_LISTEN_ADDR` | string | `""` | UDP listen address for live NetFlow v5 daemon (e.g. `:2055`). |
| `SENTINEL_NETFLOW_EXPORTER_IP` | string | `""` | Optional IPv4 filter accepting NetFlow packets only from a specific exporter. |
| `SENTINEL_STREAM_FLUSH_INTERVAL`| duration | `10s` | Memory buffer flush cadence committing aggregated observations to storage. |
| `SENTINEL_CAPTURE_SUPERVISOR` | bool | `false` | Enables autonomous Linux edge capture supervisor and heartbeat emission. |
| `SENTINEL_RETENTION_DAYS` | int | `30` | Number of days to retain raw observations (set `0` to disable pruning). |
| `SENTINEL_RETENTION_INTERVAL` | duration | `24h` | Background pruning interval for purging expired raw observations. |
| `SENTINEL_AUTH_ENABLED` | bool | `false` | Enables bearer token authentication across API endpoints. |
| `SENTINEL_AUTH_TOKEN` | string | `""` | Shared secret bearer token required for authenticated requests. |
| `SENTINEL_AUTH_REQUIRE_READ` | bool | `false` | When true, enforces token authentication on read endpoints as well as mutations. |
| `SENTINEL_ALERT_WEBHOOK_URL` | string | `""` | Outbound HTTP/HTTPS webhook URL for real-time anomaly alerts. |
| `SENTINEL_ALERT_MIN_RISK` | string | `medium` | Minimum risk severity threshold (`low`, `medium`, `high`, `critical`). |
| `SENTINEL_ALERT_TIMEOUT` | duration | `5s` | Context timeout duration for webhook HTTP POST requests. |
| `SENTINEL_ALERT_COOLDOWN` | duration | `1h` | Suppression window preventing duplicate alerts for unchanged findings. |
| `SENTINEL_DIGEST_WEBHOOK_URL` | string | `""` | Outbound HTTP/HTTPS webhook URL for scheduled executive HTML digests. |
| `SENTINEL_DIGEST_INTERVAL` | duration | `168h` (7d) | Schedule interval between automated executive digest deliveries. |
| `SENTINEL_LLM_ENDPOINT` | string | `""` | HTTP(S) endpoint for OpenAI-compatible chat completions explainer. |
| `SENTINEL_LLM_MODEL` | string | `""` | Model identifier for AI explanations (e.g. `gemini-3.5-flash-lite`). |
| `SENTINEL_LLM_API_KEY` | string | `""` | Bearer API key for AI explanation provider. |
| `SENTINEL_LLM_TIMEOUT` | duration | `2s` | Deadline for AI explanations before falling back to local deterministic templates. |

---

## Verification & Automated Checks

Sentinel includes a comprehensive automated test suite verifying backend logic, API contracts, SQLite persistence, pruning, frontend components, and containerization:

```powershell
# Complete Week 8 release verification (Go, Node/npm, and Docker required)
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\check-release-week8.ps1

# Edge container packaging and multi-platform OCI build check (AMD64 & ARM64)
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\check-edge.ps1

# Live monitoring verification and loopback PCAP capture check
node scripts/check-live.mjs --capture

# Generate fresh synthetic presentation defense evidence bundle
node .\scripts\collect-defense-evidence.mjs
```

---

## Operations & Documentation Links

- **[Operations & Deployment Guide](docs/deployment.md)**: Linux systemd installation, Docker Compose setups, security sandboxing, token authentication, retention schedules, and SQLite maintenance.
- **[Presentation Defense Guide](docs/presentation-demo.md)**: Timed 10-minute presentation guide, fallback contingencies, seeder instructions, and answers to evaluator questions.
- **[Demo Walkthrough Guide](docs/demo.md)**: Step-by-step instructions for live capture, two-PCAP analysis, baseline learning, and REST API triage.
- **[Live Simulation Walkthrough](docs/demo-script.md)**: Turnkey guide for running the progressive offline demo (`.\start.cmd --demo-seed`).
- **[Edge Appliance Deployment](docs/edge-deployment.md)**: Instructions for Raspberry Pi 4/5 64-bit edge appliances, NetFlow v5, switch SPAN/mirroring, and edge supervisor heartbeats.
- **[Live Monitoring Policy & Verification](docs/live-monitoring-verification.md)**: Details on risk severity policy, delivery thresholds, and loss counter reporting.
- **[Project Synthesis & Evaluation](docs/project-synthesis.md)**: Research synthesis, evaluation benchmarks, confusion matrices, and architectural analysis.
- **[Release Readiness](docs/release-readiness.md)**: Release gates, audit checklists, and staging procedures.


### Shared portal email workflow

Workspace owners can configure SMTP sender/Reply-To and explicit recipients in
**Settings > Email delivery & audit reports**. The portal supports severity-filtered
alerts, cooldowns/rate limits, grouped digests, and confirmed send-now or scheduled
HTML audit attachments with durable email outcomes separate from webhooks.
See [Email setup and verification](docs/email-delivery.md). Controlled local SMTP
tests pass; controlled manager/IT mailbox receipt, report rendering and manual
Reply-To follow-up were verified on November 19, 2026. Other installations must
configure their own sender and recipient inboxes. Browser sign-in does not start a packet collector.


### Operator command-line tools

The five original tools share help/version, JSON configuration defaults, verbose
diagnostics, machine-readable output and consistent exit codes. Interactive progress
is separate from report stdout; existing reports are not overwritten. See the
[CLI guide](docs/cli.md) for command-specific database scope, safe pruning previews,
benchmark progress, configuration precedence and script examples.

### Browser-trusted private access

Sentinel supports a registered DuckDNS hostname with an automatically renewed
Let's Encrypt certificate while listening only on the detected private LAN IP.
No router port forwarding or public dashboard hosting is required. After one-time
hostname/token setup, the same normal launch command handles DNS, HTTPS and
renewal. See [browser-trusted LAN HTTPS](docs/collector-portal.md#browser-trusted-https-while-keeping-sentinel-lan-only).

### Final demo support

- [Troubleshooting](docs/troubleshooting.md): capture permissions, LAN/TLS access, database locks, resets and email.
- [Code quality](docs/code-quality.md): the enforced checks and their limits.
- Final verification: `powershell -File scripts/check-release-week9.ps1`, or `sh scripts/check-release-week9.sh` on Linux.
- Linux desktop launch: `sh ./start.sh` for real capture or `sh ./start.sh --demo-seed` for simulation. Native Linux capture requires a correctly authorized dumpcap helper; cross-builds alone do not verify it.


### Local files you may need

See [the local file layout](docs/local-files.md) for the database and credential map.

- Demo sign-in passwords: `.sentinel/demo/portal/demo-accounts.json`.
- Launcher settings: `.sentinel/shared/config/desktop-launch.json`.
- Browser-trusted HTTPS settings: `.sentinel/shared/config/public-https.json`; private token: `.sentinel/shared/https/duckdns-token.txt`.
- Real-mode databases and accounts: `.sentinel/live/`; demo data: `.sentinel/demo/`.
- Logs: `.sentinel/live/logs/` and `.sentinel/demo/logs/`; verification output: `.sentinel/shared/checks/`.
- Open `.sentinel/README.md` or either mode’s README for a map of the files.
- Captures: `.sentinel/live/captures/`; older retained data: `.sentinel/shared/archive/`.
- Final documents: `output/pdf/` and `output/presentations/`.

Generated launcher logs keep the latest five runs per mode; verification jobs keep
three runs per kind. Running processes and unmarked operator files are preserved.
Account databases, real/demo data, tokens and certificate keys are never included
in automatic run pruning. Installed frontend dependencies remain available for
offline launches. The local `.sentinel/README.md` lists the current file locations.
