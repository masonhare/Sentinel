# PDF Requirements Review

## Scope

This review checks the Project Sentinel codebase against the project brief in `Sentinel.pdf`. The PDF describes a controlled small-network monitoring and behavioral-analysis system that collects metadata, builds historical baselines, detects meaningful deviations, and presents evidence for user review.

## Week 2 State of the Project Assessment

With Week 2 complete (including tasks W2-01 through W2-13), the project has advanced from an initial scaffold to a fully functional, tested end-to-end behavioral analysis loop.

| Requirement Area (from `Sentinel.pdf`) | Implementation Status | Code Location |
| --- | --- | --- |
| **Small-network behavioral analysis scope** | Core architecture focuses strictly on "what changed relative to historical behavior" rather than general enterprise dashboarding or raw packet dumps. | `internal/core`, `internal/baseline`, `internal/detect` |
| **Network metadata collection** | `collect.Collector` interface and `collect.FixtureCollector` ingest normalized metadata (device ID, destination, protocol, bytes, connection counts, timestamps). | `internal/collect/collector.go`, `internal/collect/fixture.go` |
| **Feature extraction** | `core.DeviceFeatures` and `baseline.ExtractFeatures` compute measurement intervals, activity hours, destinations, volume totals, and connection rates. | `internal/core/features.go`, `internal/baseline/builder.go` |
| **Historical database** | `core.ObservationStore` and `core.BaselineStore` contracts implemented with durable, concurrency-safe SQLite storage (`modernc.org/sqlite`) and in-memory test stores. | `internal/store/sqlite_observation.go`, `internal/store/sqlite_baseline.go`, `internal/store/observation_memory.go`, `internal/store/baseline_memory.go` |
| **Behavioral baseline learning** | `baseline.Build` derives `core.BaselineSnapshot` records per device with normal volume ranges, connection ranges, distinct destinations, and UTC activity windows. | `internal/core/baseline.go`, `internal/baseline/builder.go` |
| **Change / anomaly detection** | `detect.Detector` flags all four PDF change categories: new devices, new communication destinations, traffic volume spikes, and unusual activity timing outside normal windows. | `internal/detect/detector.go` |
| **Evidence & risk analysis** | `core.BehavioralChange` records preserve evidence observation slices, risk severity (`low`, `medium`, `high`, `critical`), and triage workflow states. | `internal/core/change.go`, `internal/detect/detector.go`, `internal/store/memory.go` |
| **End-to-end app layer wiring (W2-12)** | `app.App` coordinates health checks, fixture ingestion, storage updates, baseline management, and change reporting through core types with interface abstraction. | `internal/app/app.go` |
| **Evaluation framework (W2-10, W2-11)** | Canonical normal fixture and 4 controlled deviation scenarios scored via `cmd/evaluate`. Verifies expected/detected changes, 0 false positives, 0 false negatives, and latency metrics. | `internal/evaluate/report.go`, `cmd/evaluate/main.go` |
| **Web/Mobile dashboard** | React/Vite frontend scaffold created in `frontend/` with component library, mock data, and Devices page. HTTP API endpoints planned for Week 3. | `frontend/`, `docs/frontend-api-contracts.md`, `docs/kanban/COMP-490/week-3.md` |
| **Optional AI explanation** | Kept cleanly decoupled as an optional downstream consumer of detector evidence, as specified in the PDF. | Planned for post-dashboard phases. |

## Week 1 Baseline Alignment (Historical)

| Requirement Area | Week 1 Status | Week 2 Outcome |
| --- | --- | --- |
| Controlled small-network scope | Scaffold was local, simple, and fixture-driven. | Maintained; all stores run locally via SQLite or memory. |
| Metadata rather than payload inspection | `core.Observation` captured metadata fields. | Validated in feature extraction and change detection without payload inspection. |
| Network/device collection | Interface defined with fixture collector only. | Ingest pipeline operational; live adapter planned for Week 3. |
| Feature extraction | Raw observation fields only. | Implemented in `internal/core/features.go` and `internal/baseline/builder.go`. |
| Historical database | In-memory change store only. | SQLite observation store and SQLite baseline store implemented and verified. |
| Behavioral baseline | No baseline code existed. | Baseline snapshots, builder, and stores fully implemented and verified. |
| Change/anomaly detection | No detector implementation. | Multi-rule detector implemented for device, destination, volume, and timing. |
| Evidence and risk analysis | Change model had evidence slice. | Detector maps matching observations into immutable change evidence. |
| Dashboard/API path | API contracts drafted in docs. | Frontend scaffold built; Week 3 kanban prioritizes HTTP REST API. |
| Evaluation framework | Evaluation fixtures defined. | Evaluation scoring report and automated metrics runner implemented in `cmd/evaluate`. |

## Remaining Gaps (Addressed in Week 3 & Beyond)

1. **Live network collection adapter**: Currently relies on fixture collector; live packet capture / router flow logs need to be implemented.
2. **HTTP REST API**: Backend services need HTTP endpoints for health, changes, observations, and device summaries to connect with the frontend.
3. **Frontend-Backend Integration**: The React frontend currently uses mock data; it needs to be wired to the Go backend API.
4. **Change triage workflow**: Analysts need API and UI capabilities to transition change statuses (`reviewing`, `explained`, `dismissed`).
