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
| W4-06 | Medium | Improve frontend operational states | The dashboard distinguishes unconfigured collection, empty captures, stale data, import-only mode, scheduler errors, and persistent storage status. |

## Ready

None

## In Progress

None

## Done

| ID    | Priority | Task | Outcome |
|-------| --- | --- | --- |
| W4-14 | High | Patch vulnerable source-map-js dependency | Updated source-map-js from 1.2.1 to patched 1.2.2 in the frontend lockfile. Clean npm install, audit (zero reported vulnerabilities), lint, and build pass locally. |
| W4-07 | Low | Harden release checks and smoke tests | Added scoped backend CI and Node 24 frontend lint/build job, fail-fast local release script, and SQLite restart API smoke test. Full checks cover imports, training, durable reviews, and fixture evaluation. Local checks pass; GitHub execution awaits push. |
| W4-05 | Medium | Document local network collection workflow | Documented Windows interface discovery and timed captures, classic PCAP conversion, SQLite import, baseline training, later-capture analysis, flow formats, API/UI verification, visibility limits, and troubleshooting. Commands checked against implementation and official Wireshark documentation. |
| W4-04 | High | Add baseline training from stored observations | Implemented train-baseline CLI and reusable memory/SQLite trainer with explicit training windows, per-device/all-device selection, atomic snapshot replacement, JSON trained/skipped/error reports, cancellation, and regression tests. |
| W4-09 | High | Prevent unchanged capture replay from inflating traffic | Atomically recognize previously imported batches in memory and SQLite, including CLI imports and restarts. |
| W4-10 | High | Analyze captures across measurement windows | Partition automatic detection into appropriate device measurement windows. |
| W4-11 | High | Preserve capture observation timestamps | Do not collapse traffic at different times into the final timestamp. |
| W4-12 | Medium | Report durable finding storage accurately | Runtime API and review UI describe configured SQLite versus memory storage correctly. |
| W4-13 | High | Preserve finding reviews during detection replay | Duplicate detections atomically preserve reviewing/explained/dismissed status and original creation/review timestamps in memory and SQLite. New findings remain detected; evidence and descriptive fields can refresh. Regression tests cover fixture replay after SQLite restart, repeated memory cycles, concurrent saves/reviews, and explicit review transitions. Backend tests and build pass locally. |
| W4-01 | Highest | Add local PCAP import command | A developer can import a classic `.pcap` capture into Sentinel storage using `collect.NewPacketCollectorFromReader`, supporting SQLite persistence (`-db` / `SENTINEL_DATABASE_PATH`) or in-memory preview with durability warning, custom subnet CIDRs and IP/MAC device mappings, actionable error reporting for corrupt/PCAPNG formats, and graceful empty capture handling. |
| W4-02 | High | Wire configurable collection sources | `cmd/sentinel` can run scheduled analysis from configured fixture, PCAP, or flow-log sources without code changes, while preserving metadata-only collection behavior. |
| W4-03 | High | Persist behavioral findings and review status | Behavioral changes and triage review statuses are durably stored in SQLite when `SENTINEL_DATABASE_PATH` is configured, while preserving in-memory store functionality, strict context cancellation, idempotent duplicate detection by stable key, and identical HTTP API behavior. |
| W4-08 | High | Draft Week 5 Implementation Plan | `docs/kanban/COMP-490/week-5.md` defines the next operational push: multi-day baseline evaluation and comparative experiment (raw vs. behavioral), analyst investigation notes and review annotations, operational alert/webhook dispatching, optional AI/LLM natural language explanations, continuous streaming collection, behavioral audit reporting, and dashboard triage explainability. |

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
- `docs/kanban/COMP-490/week-4.md`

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
- `docs/kanban/COMP-490/week-4.md`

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
- `docs/kanban/COMP-490/week-4.md`

### W4-04 task details

Status: Done (implemented and verified locally).

Description: Build baseline snapshots from stored observations over an operator-selected training window.

Acceptance criteria:

- A command or API path can train baselines from observations already stored in memory or SQLite.
- Training requires explicit `start` and `end` timestamps and validates `end > start`.
- Training can target one device or all devices with observations in the window.
- Generated baselines are saved through `core.BaselineStore` replacement semantics.
- The response/report lists trained devices, skipped devices, source window, and validation errors.
- Tests cover normal training, empty windows, partial invalid data, per-device selection, SQLite persistence, and cancellation.
- Documentation explains that training data should represent normal behavior.

Files added/updated:

- `internal/baseline/training.go`
- `internal/baseline/training_test.go`
- `cmd/train-baseline/main.go`
- `cmd/train-baseline/main_test.go`
- `README.md`
- `docs/kanban/COMP-490/week-4.md`

Implementation notes: CLI uses an existing SQLite database; the reusable trainer supports memory stores in the same process. Default measurement interval is one hour, with explicit start/end aligned to complete UTC intervals. Invalid data preserves that device's previous baseline while valid devices can train. Cancellation may leave already-completed per-device saves. Empty intervals are not assumed idle. JSON reports include the requested source window; fixture startup can reseed sample-device baselines, so use file/no-collector mode with trained data. No HTTP mutation or new UI is introduced.

Validation: `go test -count=1 ./internal/... ./cmd/...` and `go build ./cmd/...`.

### W4-05 task details

Status: Done (documentation and command checks completed locally).

Description: Document the end-to-end local network validation workflow and its operational limits.

Acceptance criteria:

- Documentation explains that Sentinel records metadata, not encrypted payload contents.
- Windows capture instructions include interface discovery, short-duration capture, and classic PCAP export.
- The workflow covers import, starting Sentinel with SQLite, training baselines, running analysis, and inspecting APIs/frontend output.
- Limitations are explicit: host-only captures may not see other LAN devices without router capture, port mirroring, or a TAP.
- Troubleshooting covers empty captures, PCAPNG/classic PCAP mismatch, permissions, missing Npcap/Wireshark tooling, stale baselines, and scheduler intervals.
- Commands are copyable PowerShell examples.

Files added/updated:

- `docs/local-network-collection.md`
- `README.md`
- `docs/kanban/COMP-490/week-4.md`

Verification: PowerShell examples parse successfully; CLI help matches the documented flags; relative documentation links resolve. Capture options checked against official Wireshark dumpcap/editcap documentation. No live capture was started, and no existing database was changed. Live capture requires the operator's installed driver, selected interface, and permitted network.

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
- `docs/kanban/COMP-490/week-4.md`

### W4-07 task details

Status: Done locally; updated GitHub Actions execution requires a push.

Description: Tighten local and CI health checks around the Week 4 operational workflows.

Acceptance criteria:

- Backend CI avoids accidentally traversing `frontend/node_modules` when running Go tests.
- CI or documented local checks run backend build/tests and frontend lint/build.
- A smoke check verifies a capture/import or fixture-ingest path can populate observations and serve API responses.
- SQLite reopen behavior is covered for observations, baselines, and durable changes.
- Evaluation metrics remain available and passing after Week 4 storage changes.
- Documentation lists the exact commands expected before merging.

Files added/updated:

- `.github/workflows/go.yml`
- `scripts/check-release.ps1`
- `internal/httpapi/release_smoke_test.go`
- `README.md`
- `docs/kanban/COMP-490/week-4.md`

Validation: `powershell -NoProfile -File .\scripts\check-release.ps1` runs Go build/full tests, npm ci, lint, and build. `TestReleaseSmokeSQLiteRestart` verifies fixture ingestion and API review updates, then closes/reopens SQLite with no collector to prove observation, baseline, and finding persistence; it also checks API health, device totals, storage reporting, and isolated evaluation scoring. Existing CLI tests cover PCAP import/replay and baseline training. No live capture or existing database is used. GitHub-hosted workflow success is not claimed until the changes are pushed and both jobs run.

Local validation note: the source-map-js advisory found during W4-07 was subsequently resolved in W4-14. The existing large-bundle build warning remains non-fatal. Build/test success is not a general security certification.

### W4-08 task details

Status: Done (plan drafted and documented).

Description: Draft the Week 5 implementation plan to advance Project Sentinel from local capture validation and durable storage toward operational alert dispatching, multi-day baseline evaluation experiments, analyst review notes, optional AI-assisted explanation of detected deviations, continuous collection, and audit reporting.

Acceptance criteria:

- Week 5 has a dedicated Kanban document at `docs/kanban/COMP-490/week-5.md`.
- The plan defines a clear Week 5 objective and prioritization rationale rooted in `Sentinel.pdf` requirements and completed Week 4 deliverables.
- Tasks cover the core next milestones: multi-day baseline evaluation and comparative experiment (raw vs. behavioral), analyst investigation notes and triage annotations, operational alert dispatcher (webhooks/logging), optional AI/LLM natural language explanation engine, continuous streaming collection pipeline, behavioral audit report generation, and frontend explainability UI.
- Each task includes a concrete outcome, acceptance criteria, and expected files.
- Dependencies, sequencing constraints, and validation commands are explicitly documented.

Files added/updated:

- `docs/kanban/COMP-490/week-4.md`
- `docs/kanban/COMP-490/week-5.md` (new)

### W4-13 task details

Description: Prevent startup fixture replay and repeated analysis from resetting an existing operator review to detected. SQLite persistence alone previously preserved reviews only until the next detection save overwrote them.

Acceptance criteria (completed):

- A duplicate detected finding preserves an existing reviewing, explained, or dismissed status and its CreatedAt/UpdatedAt timestamps.
- Preservation happens atomically inside each store, including concurrent detection saves and review updates.
- The existing stable ID continues to identify one record; descriptive fields and evidence can still refresh.
- New finding IDs start as detected, and explicit UpdateStatus review transitions remain available.
- Regression tests reproduce the original failure and verify a real application startup replay after SQLite reopen, repeated memory-store cycles, all review statuses, and concurrent saves/reviews.
- Backend tests and build pass: `go test ./internal/... ./cmd/...` and `go build ./cmd/...`.

Files added/updated:

- `internal/core/change_store.go`
- `internal/store/change_memory.go`
- `internal/store/sqlite_change.go`
- `internal/store/review_replay_test.go` (new)
- `internal/app/review_replay_test.go` (new)
- `docs/kanban/COMP-490/week-4.md`

Previously overwritten reviews cannot be recovered by this fix; review those findings again after restarting with the updated code.

### W4-09 task details

Description: Prevent repeated imports of an unchanged, timestamped capture from inflating observation totals.

Acceptance criteria (completed):

- PCAP/flow ingestion and the PCAP CLI use an optional replay-safe store interface; ordinary SaveObservations retains its append contract.
- Identical normalized batches are stored once, independent of ordering and timestamp timezone; repeated records within a batch retain their multiplicity.
- SQLite records the batch fingerprint and observations in one transaction, surviving restart; memory stores track fingerprints for their lifetime.
- Invalid batches do not write data or reserve fingerprints. Detection can replay stored input without adding observation rows.
- Tests cover memory/SQLite replay, SQLite reopen, invalid input, changed batches, application cycles, and repeated CLI imports.

Files: `internal/core/observation_store.go`, `internal/store/import.go`, `internal/store/import_test.go`, `internal/store/observation_memory.go`, `internal/store/sqlite_observation.go`, `internal/ingest/service.go`, `cmd/import-pcap/main.go`, `cmd/import-pcap/main_test.go`, `internal/app/capture_windows_test.go`.

Scope: use immutable, non-overlapping capture files. A modified/appended or overlapping capture is a distinct batch and is not deduplicated record-by-record. Existing rows imported before this change have no fingerprint and are not retroactively deduplicated. Custom observation stores without the optional import interface retain append behavior.

### W4-10 task details

Description: Analyze multi-window captures without rejecting all observations outside the first hour.

Acceptance criteria (completed):

- Startup and automatic scheduled cycles group observations per device and UTC-aligned, half-open measurement interval.
- Use each saved baseline's measurement duration; use one hour for devices without a baseline.
- Process windows in deterministic time/device order, retaining stable finding IDs and review-preservation behavior.
- Explicit RunCycle windows keep strict validation. Baseline read/validation errors propagate.
- Regression tests cover a two-hour capture, repeated cycles, and a half-hour baseline with observations exactly on the next-window boundary.

Files: `internal/app/app.go`, `internal/app/windows.go`, `internal/app/capture_windows_test.go`.

### W4-11 task details

Description: Preserve observation timing when a capture contains repeated conversations at different times.

Acceptance criteria (completed):

- PCAP and flow aggregation combine only matching device/destination/protocol records at the same timestamp.
- Different timestamps remain separate observations with their own byte/connection totals; output order includes timestamp.
- JSON/CSV flow records require valid capture timestamps instead of silently substituting the current time on every replay.
- Tests verify PCAP/JSON/CSV timing and totals, invalid/missing flow times, and the same conversation across multiple analysis windows.

Files: `internal/collect/packet_collector.go`, `internal/collect/packet_collector_test.go`, `internal/collect/flow_collector.go`, `internal/collect/flow_collector_test.go`, `internal/app/capture_windows_test.go`.

Existing aggregated rows cannot recover discarded timestamps; use original captures and a fresh test database to verify historical timing. More precise timestamps can increase stored row counts.

### W4-12 task details

Description: Correct runtime storage reporting and frontend durability messages after SQLite finding persistence was introduced.

Acceptance criteria (completed):

- The runtime API reports configured SQLite finding storage when a database is configured and memory otherwise.
- Review dialogs show persistence/restart wording based on runtime configuration, with an explicit unknown state if configuration is unavailable.
- Settings explain SQLite durability and supported file collection without claiming live interface capture.
- Runtime tests cover both storage modes; frontend lint and build pass.

Files: `internal/httpapi/runtime.go`, `internal/httpapi/runtime_test.go`, `frontend/src/App.tsx`, `frontend/src/pages.tsx`, `frontend/src/ServiceSettings.tsx`.

### W4-14 task details

Status: Done (verified locally).

Description: Patch the transitive frontend source-map-js dependency affected by [GHSA-68fv-2mgg-jv7q](https://github.com/advisories/GHSA-68fv-2mgg-jv7q), which permits denial of service when processing malicious indexed source maps.

Acceptance criteria (completed):

- Upgrade the locked source-map-js version from 1.2.1 to patched 1.2.2 through the existing Vite -> PostCSS dependency chain.
- Keep direct dependencies and unrelated locked package versions unchanged; no forced upgrade or override is needed.
- A clean `npm ci` installs the patched version, confirmed by `npm ls source-map-js`.
- `npm audit` reports zero known vulnerabilities at verification time.
- Frontend lint and production build pass. The pre-existing bundle-size warning is unrelated to this advisory.

Files updated:

- `frontend/package-lock.json`
- `docs/kanban/COMP-490/week-4.md`

Verification from repository root:

```powershell
npm --prefix frontend ci
npm --prefix frontend ls source-map-js
npm --prefix frontend audit
npm --prefix frontend run lint
npm --prefix frontend run build
```

### Local verification for W4-09 through W4-13

Run from the repository root:

```powershell
go test -count=1 ./internal/... ./cmd/...
go build ./cmd/...
npm --prefix frontend run lint
npm --prefix frontend run build
```

The regression tests use temporary databases and generated captures, leaving `sentinel.db` untouched. For just the new replay/window regressions:

```powershell
go test -count=1 -v ./internal/app ./internal/store ./cmd/import-pcap -run 'Test(FixtureReplayPreservesReview|DetectionSavePreservesConcurrentReview|CaptureImportReplay|CaptureSpanningHoursAndReplay|AutomaticWindowsRespectDeviceBaselineDuration|RepeatedPCAPImportAfterReopen)'
```

## Week 4 Acceptance Criteria

- A local capture can be imported and inspected through existing observation and device APIs.
- Scheduled analysis can run from a configured non-fixture source.
- Findings and review status persist across restart when SQLite is configured.
- Baselines can be trained from stored observations representing normal behavior.
- Documentation covers local capture setup, limitations, and troubleshooting.
- Backend and frontend health checks remain green.
