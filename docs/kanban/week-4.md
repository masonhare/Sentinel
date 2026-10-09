# Week 4 - Local Collection Validation and Operational Persistence

## Overview

Week 4 moves Sentinel from fixture-backed and API-integrated workflows toward
repeatable local-network validation. The objective is to make live-adjacent
collection testable from a developer machine, persist the findings that operators
review, and document the setup limits clearly enough that future live adapters can
be added without changing the product contract.

The Week 3 code already provides PCAP and flow-log parsers, scheduled analysis,
SQLite observation/baseline storage, HTTP APIs, and a live-data frontend. Week 4
turns those pieces into an operator-ready path for importing captures, training
baselines from observed metadata, and reviewing durable findings.

## Prioritization Rationale

- **Highest - W4-01:** Local PCAP import is the shortest path to testing real
  network metadata with the existing collector implementation.
- **High - W4-02 through W4-04:** Configurable collector wiring, durable findings,
  and baseline training make repeated local validation meaningful across process
  restarts.
- **Medium - W4-05, W4-06:** Documentation and frontend operational states reduce
  ambiguity when captures are empty, permissions are missing, or collection is not
  configured.
- **Low - W4-07:** Release hardening is important, but it should follow the core
  local validation path.

Priority is not execution order. For example, durable finding storage can proceed
in parallel with PCAP import, but frontend operational states should consume the
final API behavior from the backend tasks.

## Backlog

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W4-04 | High | Add baseline training from stored observations | Operators can build or refresh baseline snapshots from a selected historical observation window instead of relying only on bundled evaluation fixtures. |
| W4-05 | Medium | Document local network collection workflow | The repo explains how to capture traffic safely on a local network, convert/export supported formats, import observations, train baselines, and validate dashboard output. |
| W4-06 | Medium | Improve frontend operational states | The dashboard distinguishes unconfigured collection, empty captures, stale data, import-only mode, scheduler errors, and persistent storage status. |
| W4-07 | Low | Harden release checks and smoke tests | Local and CI checks cover backend, frontend, import workflows, persistence reopen behavior, and a minimal API smoke path. |

## Ready

None

## In Progress

None

## Done

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W4-01 | Highest | Add local PCAP import command | A developer can import a classic `.pcap` capture into Sentinel storage using `collect.NewPacketCollectorFromReader`, supporting SQLite persistence (`-db` / `SENTINEL_DATABASE_PATH`) or in-memory preview with durability warning, custom subnet CIDRs and IP/MAC device mappings, actionable error reporting for corrupt/PCAPNG formats, and graceful empty capture handling. |
| W4-02 | High | Wire configurable collection sources | `cmd/sentinel` can run scheduled analysis from configured fixture, PCAP, or flow-log sources without code changes, while preserving metadata-only collection behavior. |
| W4-03 | High | Persist behavioral findings and review status | Behavioral changes and triage review statuses are durably stored in SQLite when `SENTINEL_DATABASE_PATH` is configured, while preserving in-memory store functionality, strict context cancellation, idempotent duplicate detection by stable key, and identical HTTP API behavior. |

### W4-01 task details

Description: Add a small command for importing local PCAP files into the configured observation store.

Acceptance criteria:

- A command such as `go run ./cmd/import-pcap -file <path>` opens a classic PCAP file and uses `collect.NewPacketCollectorFromReader`.
- The command supports `SENTINEL_DATABASE_PATH`; without a database path it reports parsed observations but warns that results are not durable.
- Imported observations are saved through `core.ObservationStore`, not by bypassing storage interfaces.
- Optional flags allow a local subnet CIDR and simple IP-to-device mappings for clearer device IDs.
- Empty captures return a clear `no observations collected` message without a panic.
- Unsupported or corrupt capture formats return actionable errors.
- Tests cover successful import, empty captures, corrupt files, mapper options, and SQLite persistence.
- README or Week 4 collection docs show a Windows-friendly capture/import example.

Files added/updated:

- `cmd/import-pcap/main.go`
- `cmd/import-pcap/main_test.go`
- `internal/collect/packet_collector.go`
- `internal/collect/packet_collector_test.go`
- `README.md`
- `docs/kanban/week-4.md`

### W4-02 task details

Description: Make runtime collection sources configurable so scheduled analysis can run against fixture, PCAP, or flow-log inputs.

Acceptance criteria:

- Configuration exposes an explicit collection source, for example `SENTINEL_COLLECTOR_SOURCE=fixture|pcap|flow`.
- PCAP and flow-log paths are configured separately from fixture scenario names.
- `cmd/sentinel` wires the selected collector before startup analysis and scheduled analysis.
- Misconfigured sources fail startup with clear errors rather than silently running without collection.
- Empty collection windows during scheduling are logged and skipped consistently with existing scheduler behavior.
- Flow-log configuration supports the existing auto, JSON, CSV, and NetFlow v5 parser modes.
- Tests cover config parsing, source selection, invalid combinations, startup errors, and scheduled PCAP/flow collection.

Files added/updated:

- `internal/config/config.go`
- `internal/config/config_test.go`
- `cmd/sentinel/main.go`
- `cmd/sentinel/main_test.go`
- `internal/app/app.go`
- `internal/app/app_test.go`
- `internal/collect/packet_collector.go`
- `internal/collect/flow_collector.go`
- `internal/httpapi/runtime.go`
- `README.md`
- `docs/kanban/week-4.md`

### W4-03 task details

Description: Add durable storage for behavioral changes and triage review status when SQLite is configured.

Acceptance criteria:

- A `core.ChangeStore`-style interface separates change persistence from the current in-memory implementation.
- SQLite stores behavioral changes, evidence, status, creation timestamps, and review update timestamps.
- `GET /api/changes`, `GET /api/changes/{id}`, and `PATCH /api/changes/{id}` behave the same against memory and SQLite stores.
- Review updates survive process restart when `SENTINEL_DATABASE_PATH` is set.
- Duplicate detection output is either idempotent by stable key or intentionally stored with documented semantics.
- Tests cover save/get/list/filter/update behavior, persistence across reopen, evidence ownership, invalid statuses, and concurrent updates.
- Existing memory-store behavior remains available for tests and no-database local runs.

Files added/updated:

- `internal/core/change_store.go`
- `internal/store/change_memory.go`
- `internal/store/change_memory_test.go`
- `internal/store/sqlite_change.go`
- `internal/store/sqlite_change_test.go`
- `internal/app/app.go`
- `internal/app/database_test.go`
- `internal/httpapi/changes.go`
- `internal/httpapi/changes_test.go`
- `internal/httpapi/triage.go`
- `internal/httpapi/triage_test.go`
- `internal/httpapi/devices.go`
- `internal/httpapi/devices_test.go`
- `internal/httpapi/overview.go`
- `internal/httpapi/overview_test.go`
- `docs/kanban/week-4.md`

### W4-04 task details

Description: Build baseline snapshots from stored observations over an operator-selected training window.

Acceptance criteria:

- A command or API path can train baselines from observations already stored in memory or SQLite.
- Training requires explicit `start` and `end` timestamps and validates `end > start`.
- Training can target one device or all devices with observations in the window.
- Generated baselines are saved through `core.BaselineStore` replacement semantics.
- The response/report lists trained devices, skipped devices, source window, and validation errors.
- Tests cover normal training, empty windows, partial invalid data, per-device selection, SQLite persistence, and cancellation.
- Documentation explains that training data should represent normal behavior.

Files expected:

- `internal/app` training method or new internal package
- `cmd/train-baseline/main.go` or HTTP handler
- `internal/httpapi` tests if exposed over API
- `README.md`
- `docs/kanban/week-4.md`

### W4-05 task details

Description: Document the end-to-end local network validation workflow and its operational limits.

Acceptance criteria:

- Documentation explains that Sentinel records metadata, not encrypted payload contents.
- Windows capture instructions include interface discovery, short-duration capture, and classic PCAP export.
- The workflow covers import, starting Sentinel with SQLite, training baselines, running analysis, and inspecting APIs/frontend output.
- Limitations are explicit: host-only captures may not see other LAN devices without router capture, port mirroring, or a TAP.
- Troubleshooting covers empty captures, PCAPNG/classic PCAP mismatch, permissions, missing Npcap/Wireshark tooling, stale baselines, and scheduler intervals.
- Commands are copyable PowerShell examples.

Files expected:

- `docs/local-network-collection.md`
- `README.md`
- `docs/kanban/week-4.md`

### W4-06 task details

Description: Improve frontend and runtime visibility for operational collection modes and failure states.

Acceptance criteria:

- Runtime API exposes collection source, configured scheduler interval, storage mode, and last analysis status when available.
- Frontend settings/readiness surfaces distinguish fixture, PCAP, flow-log, and unconfigured collection.
- Empty observation states explain whether data is absent because collection is unconfigured, no packets were collected, or filters exclude the current data.
- Scheduler/import errors are visible without replacing real data with mock data.
- Tests or documented browser checks cover runtime display, empty state copy, API failure handling, and mobile layout.

Files expected:

- `internal/httpapi/runtime.go`
- `frontend/src/ServiceSettings.tsx`
- `frontend/src/LiveDashboard.tsx`
- Frontend component tests if introduced
- `docs/kanban/week-4.md`

### W4-07 task details

Description: Tighten local and CI health checks around the Week 4 operational workflows.

Acceptance criteria:

- Backend CI avoids accidentally traversing `frontend/node_modules` when running Go tests.
- CI or documented local checks run backend build/tests and frontend lint/build.
- A smoke check verifies a capture/import or fixture-ingest path can populate observations and serve API responses.
- SQLite reopen behavior is covered for observations, baselines, and durable changes.
- Evaluation metrics remain available and passing after Week 4 storage changes.
- Documentation lists the exact commands expected before merging.

Files expected:

- `.github/workflows/go.yml`
- Possibly new frontend workflow or combined workflow
- `README.md`
- `docs/kanban/week-4.md`

## Acceptance Criteria

- A local capture can be imported and inspected through existing observation and device APIs.
- Scheduled analysis can run from a configured non-fixture source.
- Findings and review status persist across restart when SQLite is configured.
- Baselines can be trained from stored observations representing normal behavior.
- Documentation covers local capture setup, limitations, and troubleshooting.
- Backend and frontend health checks remain green.
