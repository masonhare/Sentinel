# Week 6 - Production Packaging, Operational Hardening, and High-Throughput Verification

## Overview

Week 6 transitions Project Sentinel from a desktop-focused operational prototype
and empirical evaluation artifact into a hardened, deployable network security
monitoring system. The core thesis established and evaluated in Week 5 demonstrated
that historical behavioral analysis makes anomalous network changes significantly
more detectable and interpretable than conventional threshold-based network monitoring.

Building upon the completed foundations of continuous streaming collection, durable
SQLite persistence, operational alert dispatching (webhooks), decoupled AI explanations,
native device discovery, and behavioral audit reporting, Week 6 addresses production
packaging, deployment resilience, access control boundaries, and high-throughput stress
verification.

### Milestone Scope & Boundaries

- **Focus**: Production containerization (Docker multi-stage builds with host capture
  capabilities), Linux service automation (`systemd`), operator access control and API
  authentication tokens, high-throughput capture stress benchmarking, database pruning/retention
  policies, and end-to-end release readiness.
- **Out of Scope for Week 6**: Mobile collection agents (deferred to next semester) and
  reintroduction of router firmware modifications. In-line packet dropping or firewall
  enforcement is explicitly avoided; Sentinel remains an unobtrusive, passive behavioral
  observer and triage companion.

## Prioritization Rationale

- **Highest — W6-01 (Production Containerization and Platform Packaging):**
  Enables deployment into headless server environments (home servers, small-office NAS,
  edge appliances) via multi-stage Docker builds and Linux `systemd` unit files, handling
  container network namespace capture privileges (`NET_ADMIN`, `NET_RAW`) and volume mounts cleanly.
- **High — W6-02 (API Access Control and Token Authentication) & W6-03 (High-Throughput Streaming Benchmark):**
  - **W6-02:** Introduces bearer token authentication and role boundaries (read-only observer vs.
    analyst/operator) on mutating API endpoints (`PATCH /api/changes/*`, baseline approval,
    learning triggers) ensuring multi-user or network-exposed instances cannot be modified by unauthorized clients.
  - **W6-03:** Empirically stresstests the streaming ingestion pipeline (`StreamingBuffer`, PCAP tailing,
    NetFlow UDP listener) under sustained multi-megabit/gigabit packet rates to quantify drop ratios,
    CPU saturation, and channel backpressure limits.
- **Medium — W6-04 through W6-06 (Data Retention & Pruning, Frontend Review Workflow Polish, System Health Diagnostics):**
  - **W6-04:** Configurable observation pruning and rolling retention windows to prevent SQLite database
    bloat over multi-month deployments while retaining versioned baseline profiles and audit findings.
  - **W6-05:** Frontend triage enhancements (bulk review actions, keyboard shortcuts, filter presets)
    advancing operator review efficiency.
  - **W6-06:** Detailed runtime health diagnostics (`/api/health/diagnostics`) tracking packet drops,
    buffer saturation, database busy waits, and webhook dispatch latency.
- **Low — W6-07 (Final Semester Release Documentation & Distribution Smoke Checks):**
  End-to-end automated smoke validations across all packaging targets, release notes, and demo assets.
- **Low — W6-08 (Draft Week 7 Implementation Plan):**
  Maintains project planning continuity for operational observability, notification status exposure,
  frontend quality and accessibility verification, baseline drift re-baselining, and final semester evaluation synthesis without blocking Week 6 execution.

## Backlog

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W6-05 | Medium | Frontend Review Workflow & Bulk Triage Polish | UI enhancements on the Changes & Review screen supporting bulk status transitions, quick filter presets, and persistent analyst identification preferences. |

## Ready

None

## In Progress

None

## Done

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W6-07 | Low | Release Readiness & Multi-Platform Distribution Smoke Checks | Full release check passed October 29, 2026: regression suites, frontend lint/build, native and three-target cross-builds, CLI exports/pruning, Docker image build and isolated container API/static-site/diagnostics checks. |
| W6-04 | Medium | Observation Retention Policy & Rolling Database Pruner | Background worker and CLI command pruning raw observations older than `SENTINEL_RETENTION_DAYS` while preserving baselines, finding provenance, and review notes. |
| W6-06 | Medium | System Health & Performance Diagnostics API | Auth-aware diagnostics exposes collector buffer/cadence and measured losses, database/WAL sizes and row counts, connection pools, and webhook delivery counters and latency. |
| W6-01 | Highest | Production Containerization & Systemd Service Packaging | Multi-stage Dockerfile (Go + Vite SPA) and Linux systemd service unit with documentation for network privilege modes (`NET_RAW`, `NET_ADMIN`) and persistent volume mounts. |
| W6-02 | High | API Access Control & Token Authentication | Secure bearer token middleware protecting mutating endpoints (triage, baseline approval, discovery sweeps) with backward-compatible open-by-default local development mode. |
| W6-03 | High | High-Throughput Streaming Capture Benchmark | Benchmark harness (`cmd/benchmark-stream`) measuring buffer ingestion throughput, memory stability, and drop rates under simulated 10K-100K packets/sec bursts. |
| W6-08 | Low | Draft Week 7 Implementation Plan | `docs/kanban/COMP-490/week-7.md` defines the next milestone: operational notification status indicators and API exposure, frontend test suites and accessibility hardening, live telemetry diagnostics dashboard, continuous baseline drift management, edge appliance packaging, and semester defense documentation. |

---

### W6-01 task details

Description: Create production-grade packaging for Sentinel, supporting containerized deployment (Docker/Compose) and traditional Linux service management (`systemd`).

Acceptance criteria:
- Multi-stage `Dockerfile` producing a minimal, rootless-capable scratch/alpine runtime image containing compiled Go backend and pre-built Vite static assets.
- `docker-compose.yml` demonstrating container deployment with host networking (`network_mode: host`) or mapped ports, persistent volume mounts for SQLite (`/data/sentinel.db`), and required Linux capabilities (`CAP_NET_RAW`, `CAP_NET_ADMIN`) for live packet capture.
- Systemd service definition (`packaging/systemd/sentinel.service`) with security sandboxing (`ProtectSystem=strict`, `ProtectHome=true`, `PrivateTmp=true`, `CapabilityBoundingSet=CAP_NET_RAW CAP_NET_ADMIN`).
- Clear documentation in `docs/deployment.md` detailing container deployment, Linux daemon setup, environment configuration, and host permission models across Linux and Windows.

Files expected:
- `Dockerfile`
- `docker-compose.yml`
- `packaging/systemd/sentinel.service`
- `packaging/systemd/sentinel.env`
- `docs/deployment.md`
- `docs/kanban/COMP-490/week-6.md`

Implementation notes:
- Implemented multi-stage `Dockerfile` (`node:22-alpine` frontend builder, `golang:1.24-alpine` backend builder, `alpine:3.21` rootless runtime) packaging the statically compiled Go backend (`CGO_ENABLED=0`) and pre-built Vite static assets into a minimal container image with non-root user `sentinel:sentinel` and `setcap` capture capabilities.
- Implemented `docker-compose.yml` with port mapping (`8080:8080`, `2055:2055/udp`), documented alternative `network_mode: host`, persistent named volume `sentinel-data:/data`, Linux capabilities `CAP_NET_RAW` and `CAP_NET_ADMIN`, and health check automation (`/api/health`).
- Created systemd unit definition `packaging/systemd/sentinel.service` featuring strict defense-in-depth isolation: `User=sentinel`, `ProtectSystem=strict`, `ProtectHome=true`, `PrivateTmp=true`, `ProtectControlGroups=true`, `ProtectKernelModules=true`, `ProtectKernelTunables=true`, `MemoryDenyWriteExecute=true`, `CapabilityBoundingSet=CAP_NET_RAW CAP_NET_ADMIN`, and `AmbientCapabilities=CAP_NET_RAW CAP_NET_ADMIN`.
- Created configuration template `packaging/systemd/sentinel.env` with thorough documentation of all standard production environment settings.
- Added `SENTINEL_STATIC_DIR` runtime support and SPA static asset fallback routing in `internal/httpapi` (`Server.RegisterStatic`) with unit test coverage, allowing the Go daemon to directly serve the single-page application alongside REST APIs.
- Authored comprehensive operations manual in `docs/deployment.md` detailing containerized deployment, Linux systemd service configuration, network capability models, SQLite storage persistence, and full environment variable reference.

---

### W6-02 task details

Description: Add configurable authentication and access control to Sentinel's HTTP API to secure deployments exposed on shared local networks.

Acceptance criteria:
- Configurable auth via environment variables: `SENTINEL_AUTH_TOKEN` (shared secret bearer token) and `SENTINEL_AUTH_ENABLED` (boolean, defaults to `false` for zero-friction local developer experience).
- Middleware validates `Authorization: Bearer <token>` on mutating endpoints (`PATCH /api/changes/*`, `POST /api/baselines/approve`, `POST /api/discovery/sweep`, `DELETE /api/devices/*/labels`).
- Read-only endpoints (`GET /api/overview`, `GET /api/devices`, `GET /api/changes`, `GET /api/reports/summary`) remain optionally accessible or gated based on `SENTINEL_AUTH_REQUIRE_READ` setting.
- Frontend includes auth token input/storage in settings, passing the bearer header in API client requests.
- Comprehensive test coverage for authorized, unauthorized (401), invalid scheme, and disabled auth modes.

Files expected:
- `internal/httpapi/auth.go`
- `internal/httpapi/auth_test.go`
- `internal/config/config.go`
- `frontend/src/api.ts`
- `docs/kanban/COMP-490/week-6.md`

Implementation notes:
- Implemented environment-driven configuration in `internal/config/config.go` (`SENTINEL_AUTH_ENABLED`, `SENTINEL_AUTH_TOKEN`, `SENTINEL_AUTH_REQUIRE_READ`) with validation requiring non-empty tokens when authentication is enabled. Unit test suite in `config_test.go` confirms default-disabled state, custom loading, and strict validation.
- Implemented constant-time bearer token validation middleware in `internal/httpapi/auth.go` (`subtle.ConstantTimeCompare`) guarding mutating API endpoints (`POST`, `PATCH`, `PUT`, `DELETE` under `/api/`) and optionally gating read endpoints when `SENTINEL_AUTH_REQUIRE_READ=true`. Returns RFC 6750-compliant `401 Unauthorized` with `WWW-Authenticate: Bearer` and structured JSON error responses. Exempts static assets, SPA client fallback, `/api/health`, and CORS preflight `OPTIONS` requests.
- Integrated auth middleware and dynamic `SetAuth` / `Auth` into `Server` (`internal/httpapi/server.go`) and wired in `cmd/sentinel/main.go`. Allowed `Authorization` in CORS headers.
- Exposed `authEnabled` and `authRequireRead` in `GET /api/runtime` while keeping the shared secret token completely private.
- Built exhaustive test suite in `internal/httpapi/auth_test.go` verifying disabled auth, missing bearer header, invalid schemes (Basic, Token, empty Bearer), wrong token, valid token (case-insensitive `Bearer`), open vs gated read endpoints, CORS preflight exemptions, and live server integration.
- Updated frontend client (`frontend/src/api/client.ts`, `frontend/src/api.ts`, `frontend/src/api/types.ts`) with `getAuthToken()`, `setAuthToken(token)`, and automatic `Authorization: Bearer <token>` injection for all JSON API client and direct fetch calls across panels (`LearningPanel`, `DeviceIdentity`, `DiscoveryPanel`, `NetworkReset`).
- Enhanced settings UI (`frontend/src/Settings.tsx` and `frontend/src/ServiceSettings.tsx`) to display active runtime API authentication mode badges and provide operator bearer token input, local browser storage, and clearing controls.
- Documented authentication variables in `packaging/systemd/sentinel.env`.

---

### W6-03 task details

Description: Build an automated stress benchmark suite evaluating streaming collection pipeline throughput and memory stability under high packet volumes.

Acceptance criteria:
- CLI utility `cmd/benchmark-stream` generates synthetic PCAP streams and NetFlow v5 UDP packet bursts at configurable rates (1,000 to 100,000 packets/sec).
- Measures memory residency (allocations, heap in-use), flush latency, conversation aggregation overhead, and dropped packet counts under buffer pressure.
- Validates that `StreamingBuffer` bounded ceiling (`maxEntries`) properly throttles or flushes without panicking or inducing Out-Of-Memory (OOM) failures.
- Generates a markdown/JSON summary report comparing throughput and memory consumption across varying flush intervals and traffic loads.

Files expected:
- `cmd/benchmark-stream/main.go`
- `cmd/benchmark-stream/main_test.go`
- `internal/collect/streaming_benchmark.go`
- `internal/collect/streaming_benchmark_test.go`
- `internal/collect/synthetic_traffic.go`
- `docs/benchmark-throughput.md`
- `docs/kanban/COMP-490/week-6.md`

Implementation notes:
- Added capacity boundary tracking and dropped observation counters to `StreamingBuffer` (`internal/collect/streaming_packet.go`), `StreamingPacketCollector`, and `NetFlowListener` (`internal/collect/netflow_listener.go`).
- Built streaming stress benchmark engine in `internal/collect/streaming_benchmark.go` and `synthetic_traffic.go` supporting synthetic PCAP byte streaming (`io.Pipe`), UDP NetFlow v5 burst generation, and direct buffer stress scenarios across 1,000 to 100,000 pkts/sec. Measures memory residency, flush latencies (Min, Max, Mean, P50, P95, P99), deduplication aggregation ratios, and drop counts under bounded buffer backpressure.
- Created CLI utility `cmd/benchmark-stream/main.go` supporting configurable flags (`-mode`, `-rates`, `-burst`, `-duration`, `-intervals`, `-max-entries`, `-unique-convs`, `-slow-flush`, `-quick`, `-out-md`, `-out-json`, `-json`).
- Added comprehensive unit and integration tests in `cmd/benchmark-stream/main_test.go` and `internal/collect/streaming_benchmark_test.go`, verifying memory bounded ceilings, PCAP tailing, NetFlow UDP ingestion, markdown/JSON artifact outputs, and CLI flags.
- Generated empirical benchmark results in `docs/benchmark-throughput.md` demonstrating sustained ingestion scaling up to 94,789 pkts/sec (11.57 MB/s) with peak heap strictly capped at 46.01 MB under bounded ceilings with zero OOM failure risk.

---

### W6-04 task details

Description: Implement automated rolling data retention and database pruning to prevent unbounded SQLite disk growth during continuous multi-week/month deployments.

Acceptance criteria:
- Configurable retention period via `SENTINEL_RETENTION_DAYS` (integer days, default 30; `0` disables pruning).
- Prunes raw observation rows older than the retention horizon while strictly preserving:
  - Immutable versioned baseline profiles (`baselines` / `baseline_versions`).
  - Recorded behavioral changes and triage audit notes (`changes`).
  - Manual device labels and discovery identity mappings (`devices`).
- Pruning runs periodically on a configurable schedule (e.g., daily) and can be triggered on-demand via CLI (`cmd/sentinel-prune`) or API.
- Reclaims space safely via SQLite incremental vacuum or bounded batch deletions without locking readers for prolonged intervals.
- Tests verify observation deletion boundary, preservation of findings/baselines, cancellation safety, and concurrent reader safety.

Files expected:
- `internal/store/prune.go`
- `internal/store/prune_test.go`
- `internal/app/app.go`
- `cmd/sentinel-prune/main.go`
- `docs/kanban/COMP-490/week-6.md`

---

### W6-05 task details

Description: Enhance the frontend review and triage experience with bulk actions, persistent analyst preferences, and keyboard-driven triage.

Acceptance criteria:
- Multi-select capability for behavioral changes allowing bulk status updates (e.g. marking multiple low/medium findings as "Dismissed" or "Explained" with a single shared note).
- Persistent reviewer identity field saved to browser local storage so analysts do not retype their name on each review action.
- Filter presets (e.g. "Action Required", "High Risk Only", "Unreviewed Today", "Explained Drift").
- Responsive visual feedback for batch progress, error handling, and conflict resolution.

Files expected:
- `frontend/src/pages.tsx`
- `frontend/src/api.ts`
- `docs/kanban/COMP-490/week-6.md`

---

### W6-06 task details

Description: Add runtime health and performance diagnostics endpoint providing operational visibility into collection pipelines, storage engine, and webhook dispatcher.

Acceptance criteria:
- `GET /api/health/diagnostics` returns structured operational telemetry:
  - Collection stats: packets ingested, dropped, buffer utilization percentage, current flush cadence.
  - Storage stats: SQLite database size, WAL file size, table row counts, active connection count.
  - Dispatcher stats: total alerts queued, successful webhook deliveries, failed deliveries, last delivery timestamp and latency.
- Thread-safe instrumentation in collectors and stores without introducing lock contention on hot paths.
- Unit and HTTP handler tests covering telemetry reporting and edge cases (e.g., in-memory vs SQLite storage).

Files expected:
- `internal/health/diagnostics.go`
- `internal/health/diagnostics_test.go`
- `internal/httpapi/health.go`
- `internal/httpapi/health_test.go`
- `docs/kanban/COMP-490/week-6.md`

---

### W6-07 task details

Description: Prepare final release distribution checks, cross-platform build validation, and updated user-facing operational manuals.

Acceptance criteria:
- End-to-end smoke test script (`scripts/check-release-week6.ps1` / `scripts/check-release-week6.sh`) validating Go build, tests, frontend build, container image build, and CLI export commands.
- Verification of cross-compilation for Linux (`linux/amd64`, `linux/arm64`) and Windows (`windows/amd64`).
- Updated `README.md` and `docs/demo.md` reflecting Week 6 production packaging, token authentication, and data retention options.

Files expected:
- `scripts/check-release-week6.ps1`
- `docs/release-readiness.md`
- `docs/kanban/COMP-490/week-6.md`
- `README.md`

---

### W6-08 task details

Status: Done (plan drafted and documented).

Description: Draft the Week 7 implementation plan to advance Project Sentinel from production packaging and access control into operational observability, notification feedback loops, frontend quality and accessibility verification, baseline drift re-learning, edge appliance packaging, and final semester evaluation synthesis.

Acceptance criteria:
- Week 7 has a dedicated Kanban document at `docs/kanban/COMP-490/week-7.md` (and alias `docs/kanban/week7.md`).
- The plan defines clear operational and quality goals addressing the remaining gaps from Weeks 5 and 6 (specifically exposing alert dispatch state, live diagnostics UI, automated testing, and accessibility).
- Tasks define concrete outcomes, acceptance criteria, and expected files.
- Dependencies, sequencing constraints, and validation standards are documented.

Files expected:
- `docs/kanban/COMP-490/week-6.md`
- `docs/kanban/COMP-490/week-7.md`
- `docs/kanban/week7.md`

---

## Week 6 Acceptance Criteria

- Production packaging available via multi-stage Dockerfile and Linux systemd unit.
- Mutating API endpoints can be secured with bearer token authentication.
- High-throughput streaming benchmark quantifies collection pipeline throughput and memory ceiling.
- Rolling retention policy prunes old raw observations without data loss for baselines or findings.
- Operational health and diagnostics endpoint exposes live collector and database telemetry.
- Automated release checks confirm backend, frontend, container, and CLI deliverables pass cleanly.

## W6-04, W6-06 and W6-07 implementation notes

- Retention defaults to 30 days, runs at startup and every 24 hours, and can be disabled with `SENTINEL_RETENTION_DAYS=0`. `SENTINEL_RETENTION_INTERVAL` changes cadence. The pruning CLI previews by default and requires `-apply` to delete. Only old raw observations are deleted in bounded transactions; baseline versions, findings/evidence, review notes, identity/learning records and import deduplication remain intact. Freed pages are reused without a blocking full VACUUM.
- Tests cover the strict cutoff, preview/apply, cancellation after committed batches, concurrent readers, protected records, disabled retention and recurring execution.
- Diagnostics distinguishes capacity rejections recovered by retry from unrecoverable retry losses. Flush failures are separate, and OS/driver/socket drops are unavailable. PCAP counters count attributed packets; NetFlow counters count flow records. No secret, webhook URL or database path is returned.
- The authenticated desktop launcher now supplies both bearer authorization and the existing capture token for coverage heartbeats.
- Release scripts run regression checks, frontend lint/build, native and Linux amd64/arm64 plus Windows amd64 builds, isolated fixture API/static-site checks, audit exports and pruning checks. Docker verification is mandatory by default. Explicit `-SkipDocker` / `--skip-docker` records an incomplete release validation rather than claiming container readiness.
- See `docs/release-readiness.md` for commands and measurement limits. W6-05 remains outside this implementation.

W6-07 final verification: `.sentinel/release-week6-2026-10-30T04-31-02-196Z-24776/release.json` records `docker: passed` and `complete: true`. Removed baked-in file capabilities from the container binary after they prevented startup under the default capability bounding set; deployment-specific capture privileges remain runtime configuration.
