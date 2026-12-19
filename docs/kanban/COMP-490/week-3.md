# Week 3 — HTTP API, Triage Workflows, and Persistence Hardening

## Overview

Week 3 shifts focus from batch evaluation to interactive and integration workflows.
The objective is to expose Sentinel's detection engine and storage layers through
HTTP APIs, connect the frontend dashboard to live backend data, support basic
operator review workflows, and harden persistence failure handling.

Work packages are tracked on the Kanban board below.

## Prioritization Rationale

- **Highest — W3-01:** HTTP server skeleton is the prerequisite for all API endpoints.
- **High — W3-02 through W3-06, W3-08, W3-09, W3-13:** Core endpoints (`/api/health`, `/api/changes`, `/api/observations`, `/api/devices`), triage review, and frontend integration deliver end-to-end functionality. W3-13 hardens SQLite initialization so deployments never silently lose data.
- **Medium — W3-07, W3-10, W3-11:** Baseline inspection supports frontend explainability; live capture and scheduling move Sentinel toward continuous operation.
- **Low — W3-12, W3-14:** Additional evaluation access is lower priority because a working CLI JSON report already exists. Week 4 planning preserves continuity but does not block Week 3 runtime functionality.

Priority is not execution order: dependent tasks must wait for their prerequisites.
For example, review updates build on change lookup, and frontend integration needs
usable endpoints. The completed W3-13 priority records its importance, not remaining work.

## Backlog

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |

## Ready

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |

## Done

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W3-09 | High | Connect frontend dashboard to backend API | Live API is the default. UI exposes health, real 24-hour overview aggregates, devices, complete baseline snapshots, UTC/device/protocol observation queries and export, finding filters/details/review updates, full fixture evaluation and export, and read-only effective runtime configuration. Preview samples are explicit; errors never substitute mocks. Go tests/build and frontend lint/build pass; browser checks verify real totals, protocol/device filtering, saved reviews, runtime settings, evaluation, mobile width and offline errors. |
| W3-14 | Low | Draft Week 4 implementation plan | `docs/kanban/COMP-490/week-4.md` defines the next operational push: local PCAP import, configurable collector source wiring, durable finding/review storage, baseline training from captured observations, collection runbooks, frontend operational states, and release hardening. |
| W3-12 | Low | Add evaluation export and metrics API | `GET /api/evaluation` runs the existing isolated fixture evaluation and returns scoring, expected/detected findings, and per-scenario detector execution latency as JSON. Wired in `cmd/sentinel`; report export documented; HTTP contract, cancellation, failures, and scoring mismatch tests pass. Tests and build pass locally. |
| W3-11 | Medium | Implement periodic analysis scheduler | `App` exposes a cancellable scheduled analysis loop that runs collection, observation storage, and detection on a configured interval. `cmd/sentinel` starts it in the background when `SENTINEL_ANALYSIS_INTERVAL` is set, while HTTP serving continues and cancellation shuts both down cleanly. |
| W3-10 | Medium | Design live network collection adapter | `collect.PacketCollector` and `collect.FlowLogCollector` capture network metadata from live packet streams (PCAP) and router flow exports (NetFlow v5, JSON, CSV), mapping monitored devices and aggregating traffic flows without inspecting encrypted payloads. Verified with unit tests and ingest pipeline integration. |
| W3-06 | High | Implement device inventory API | `GET /api/devices` returns known devices, last seen timestamps, traffic totals, and open change counts. Implemented in `internal/httpapi`, backed by `store.ObservationMemoryStore` and `store.SQLiteObservationStore` via `core.DeviceReader`, wired in `cmd/sentinel/main.go`, and verified with unit and integration contract tests. |
| W3-05 | High | Implement observations query API | `GET /api/observations` allows querying historical observations by device ID and `[start, end)` time window, with optional protocol filter. Implemented in `internal/httpapi`, wired in `cmd/sentinel/main.go`, and verified through unit and integration contract tests against memory and SQLite stores. |
| W3-08 | High | Add API integration and contract tests | Completed integration/contract coverage for the implemented health, findings, review-update, and baseline endpoints through real HTTP requests with memory/SQLite observation and baseline stores. Verifies camelCase JSON, evidence, UTC timestamps, filtering after updates, error responses, CORS headers, and request deadlines reaching storage. Tests and build pass. Observation/device endpoints are outside this completed coverage; extend the suite when W3-05 and W3-06 land. |
| W3-07 | Medium | Implement baseline inspection API | `GET /api/baselines/{deviceId}` returns the current snapshot through `core.BaselineReader`, with camelCase JSON, UTC timestamps, explicit duration strings, destinations, byte/connection ranges, and UTC activity windows. Tests cover memory and SQLite readers, snapshot replacement, empty arrays, exact IDs, missing/invalid IDs, methods, cancellation, and store failures. Tests and build pass. |
| W3-04 | High | Implement change triage status endpoint | `PATCH /api/changes/{id}` validates JSON review statuses and atomically saves status plus UTC updatedAt in the existing memory store, preserving other fields. Supports reviewing/explained/dismissed and reopening; identical-status retries are no-ops. Tests cover read-after-write, invalid requests, cancellation, timestamps, ownership, and concurrent updates. Tests and build pass. Updates survive subsequent requests, not process restart; durable finding storage remains future work. |
| W3-03 | High | Implement behavioral changes API | `GET /api/changes` lists findings in store order with exact deviceId, risk, and status filters combined using AND; `GET /api/changes/{id}` returns one finding. Uses camelCase JSON and UTC timestamps including evidence, empty arrays for no matches, and JSON 400/404/405/500 errors. Filter, serialization, ordering, empty-store, detail, and error tests pass; build passes. |
| W3-02 | High | Implement health check endpoint | `GET /api/health` uses the application readiness checker and returns camelCase JSON with service, environment, ready, message, and a UTC checked timestamp. Ready responses use 200; unready responses use 503; unsupported methods use 405. Tests cover JSON, timestamps, readiness, cancellation, CORS, and method handling. Tests and build pass. |
| W3-01 | Highest | Add HTTP server skeleton and routing | `cmd/sentinel` starts the `internal/httpapi` server on the configured port after startup analysis. Includes extensible routing, request/read/write timeouts, configurable CORS, signal-driven graceful shutdown, and database cleanup. Tests cover routing, CORS, request cancellation, active-request draining, and occupied-port errors. Tests and build pass. |
| W3-13 | High | Report configured database initialization failures instead of silently using memory | `app.New` returns an error when either configured SQLite store cannot initialize. Startup stops with a clear error, partially opened connections are released, and memory remains the default when no database path is configured. `App.Close` releases application-owned stores. Tests and build pass. |

### W3-11 task details

Description: Add a configurable background scheduler so Sentinel can repeatedly run collection, persistence, and detection without restarting the process.

Acceptance criteria:

- `SENTINEL_ANALYSIS_INTERVAL` configures the recurring analysis cadence using Go duration strings such as `1h`, `5m`, or `30s`; the default `0` disables scheduled analysis.
- `App.StartScheduledAnalysis` starts a cancellable background loop, and `App.RunScheduledAnalysis` provides the blocking loop for direct callers and tests.
- Each tick runs the existing `RunCycle` path, preserving the same collector, observation store, baseline store, detector, and change store behavior as a manual cycle.
- Empty collection windows (`collect.ErrNoObservations`) are logged and skipped so live adapters can continue waiting for later traffic.
- Other cycle errors stop the scheduler and are surfaced to `cmd/sentinel`; command startup cancels HTTP serving if the scheduler exits unexpectedly.
- Context cancellation stops the scheduler cleanly without reporting a failure.
- Tests cover repeated scheduled cycles, stored observations, scheduler cancellation, interval validation, missing collectors, and environment configuration.
- `go test ./...` and `go build ./...` pass.

Files added/updated:

- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/app/app.go`
- `internal/app/app_test.go`
- `cmd/sentinel/main.go`
- `README.md`
- `docs/kanban/COMP-490/week-3.md`

### W3-10 task details

Description: Design and implement live network collection adapters capturing network metadata from test routers or packet interfaces, adhering strictly to the metadata-only requirement in `Sentinel.pdf` and implementing `collect.Collector`.

Acceptance criteria:

- `collect.DeviceMapper` attributes monitored devices by mapping local IP/MAC identifiers to friendly device names while distinguishing local from remote endpoints using configurable CIDR subnets or RFC 1918 / RFC 4193 defaults.
- `collect.PacketCollector` parses pure-Go PCAP streams without CGO/libpcap dependencies, supporting Ethernet II, 802.1Q VLAN, Linux SLL, IPv4, IPv6, TCP, UDP, ICMP, microsecond/nanosecond timestamps, and big/little endian byte orders.
- Well-known port identification maps standard traffic to descriptive protocol names (`https`, `http`, `dns`, `ssh`, `rtsp`, `ipp`, `ntp`, `mqtt`).
- Packets are aggregated by `(DeviceID, Destination, Protocol)`, accumulating bytes and connection counts with UTC timestamps.
- `collect.FlowLogCollector` parses router exports including binary NetFlow v5 datagrams, line-delimited JSON flow records, and CSV records with format auto-detection.
- Empty streams return `collect.ErrNoObservations`.
- Stream iteration honors context cancellation (`ctx.Done()`).
- All output observations are validated against `core.Observation.Validate()`.
- End-to-end integration verified with `ingest.Service`.
- Unit tests cover packet decoders, endianness, VLANs, IPv6, inbound/outbound directions, flow log formats, error cases, and cancellation.
- `go test ./...` and `go build ./...` pass.

Files added/updated:

- `internal/collect/device_map.go`
- `internal/collect/device_map_test.go`
- `internal/collect/packet_collector.go`
- `internal/collect/packet_collector_test.go`
- `internal/collect/flow_collector.go`
- `internal/collect/flow_collector_test.go`
- `internal/ingest/service_test.go`
- `docs/network-collection-adapter.md`
- `docs/kanban/COMP-490/week-3.md`

### W3-06 task details

Description: Implement device inventory API returning known devices, last seen timestamps, traffic totals (bytes and connections), and open change counts.

Acceptance criteria:

- `GET /api/devices` returns known devices sorted by `deviceId` ascending.
- Aggregate traffic totals (`totalBytes`, `totalConnections`) and `lastSeen` timestamp in UTC calculated across historical observations.
- Open behavioral changes count computed per device (status `detected` or `reviewing`).
- Responses serialize as camelCase JSON array matching frontend contracts.
- Empty store returns an empty JSON array `[]`, not `null`.\n- Unsupported methods return HTTP 405 with `Allow: GET, HEAD`.
- Request cancellation returns HTTP 503.
- Database store failures return HTTP 500 without exposing internal details.
- Core interfaces (`core.DeviceTraffic`, `core.DeviceReader`) implemented by `store.ObservationMemoryStore` and `store.SQLiteObservationStore`.
- Registered on `httpapi.Server` and wired in `cmd/sentinel/main.go`.
- Unit tests cover memory and SQLite store implementations, HTTP handler, and real store integration.
- `go test ./...` and `go build ./...` pass.

Files added/updated:

- `internal/core/device.go`
- `internal/core/observation_store.go`
- `internal/store/observation_memory.go`
- `internal/store/sqlite_observation.go`
- `internal/store/observation_store_test.go`
- `internal/httpapi/devices.go`
- `internal/httpapi/devices_test.go`
- `internal/httpapi/integration_test.go`
- `cmd/sentinel/main.go`
- `docs/frontend-api-contracts.md`
- `docs/kanban/COMP-490/week-3.md`

### W3-05 task details

Description: Implement historical observation query endpoint allowing operators and the frontend to query observations for an exact device ID across a half-open `[start, end)` time window, with optional protocol filtering.

Acceptance criteria:

- `GET /api/observations` validates required `deviceId` (with fallback `device_id`), `start`, and `end` query parameters.
- Window validation enforces half-open `[start, end)` with `end` strictly after `start`.
- Optional `protocol` filter performs case-insensitive filtering on matching observations.
- Responses serialize as camelCase JSON array (`deviceId`, `destination`, `protocol`, `bytes`, `connections`, `observedAt` in UTC).
- Empty results return an empty JSON array `[]`, not `null`.
- Missing or invalid query parameters return JSON HTTP 400.
- Unsupported methods return HTTP 405 with `Allow: GET, HEAD`.
- Request cancellation returns HTTP 503.
- Database store failures return HTTP 500 without exposing internal details.
- Registered on `httpapi.Server` and wired in `cmd/sentinel/main.go`.
- Unit and integration tests cover memory and SQLite stores.
- `go test ./...` and `go build ./...` pass.

Files added/updated:

- `internal/httpapi/observations.go`
- `internal/httpapi/observations_test.go`
- `internal/httpapi/integration_test.go`
- `cmd/sentinel/main.go`
- `docs/frontend-api-contracts.md`
- `docs/kanban/COMP-490/week-3.md`

### W3-13 task details

Description: Make configured SQLite initialization failures visible so the application cannot silently use temporary memory when persistent storage was requested.

Acceptance criteria:

- With no database path configured, the application uses memory storage.
- With a valid database path, both SQLite stores initialize and saved observations and baselines survive reopening.
- If either SQLite store fails to initialize, construction returns no application and a clear error; command startup exits unsuccessfully.
- If baseline initialization fails after observation storage opens, the observation connection is closed.
- Application shutdown closes application-owned database stores; injected stores remain the caller's responsibility.
- Regression tests cover invalid paths, invalid database contents, persistence, partial initialization cleanup, and store ownership.
- `go test ./...` and `go build ./...` pass (verified locally).

Files added/updated:

- `internal/app/app.go`
- `internal/app/app_test.go`
- `internal/app/database_test.go` (new)
- `cmd/sentinel/main.go`
- `README.md`
- `docs/kanban/COMP-490/week-3.md`

### W3-14 task details

Description: Draft the Week 4 implementation plan so the project can move from API/frontend integration toward local-network validation and operational persistence.

Acceptance criteria:

- Week 4 has a dedicated Kanban document at `docs/kanban/COMP-490/week-4.md`.
- The plan names a clear Week 4 objective and prioritization rationale.
- Tasks cover local PCAP import, configurable collector source wiring, durable finding/review storage, baseline training from captured observations, collection documentation, frontend operational states, and release hardening.
- Each task has a concrete outcome and acceptance criteria.
- Dependencies and sequencing constraints are visible enough for implementation planning.

Files added/updated:

- `docs/kanban/COMP-490/week-3.md`
- `docs/kanban/COMP-490/week-4.md` (new)


## Acceptance Criteria

- `go test ./...` passes.
- HTTP server starts with `cmd/sentinel` and handles graceful termination.
- HTTP endpoints match `docs/frontend-api-contracts.md` JSON shapes.
- Behavioral change status transitions are validated and persisted.
- Observations and baselines are queryable by device identifier and window.
- In-memory and SQLite-backed configurations are supported behind storage interfaces.
- Frontend can toggle between mock data and backend API.
