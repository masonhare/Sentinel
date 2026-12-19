# Week 2 Kanban

Week 2 turns the Week 1 scaffold into a repeatable behavioral analysis loop: ingest observations, persist them, derive baselines, detect controlled changes, and expose enough state for later UI work.

## Goal

Implement the first end-to-end path from fixture collection through observation storage, baseline construction, and change detection.

## Ready

None

## Done

| ID | Task | Outcome |
| --- | --- | --- |
| W2-12 | Wire ingestion and detection in app layer | `internal/app.App` coordinates health checks, fixture ingestion, storage, baseline models, and change detection behind core interfaces (`core.ObservationStore`, `core.BaselineStore`). The application supports both in-memory and SQLite-backed storage, seeds baseline snapshots, and reports detected changes through existing core types (`[]core.BehavioralChange`). Unit tests verify end-to-end cycles, normal fixtures (zero changes), all four controlled deviations, store swappability, output reporting, and cancellation. |
| W2-13 | Draft Week 3 implementation plan | `docs/kanban/COMP-490/week-3.md` defines HTTP API endpoints (`/api/health`, `/api/changes`, `/api/observations`, `/api/devices`), triage review workflows, frontend integration, live collection adapters, and periodic analysis runners. |
| W2-10 | Add fixture-based evaluation tests | Later fixture replays verify normal behavior and all four deviations, including daytime changes mixed with normal devices. Tests check the expected rule, device, evidence, status, timestamps, input preservation, and repeatability with fresh baselines and reversed input. `go test ./...` passes. |
| W2-11 | Add evaluation metrics report | `go run ./cmd/evaluate` reports per-scenario expected/detected findings, false positives, false negatives, true positives, and detector execution latency, with aggregate finding counts. Scoring tests cover missed, extra, duplicate, and incorrectly attributed findings. Tests, build, and report execution passed; verified totals: 4 expected, 4 detected, 0 false positives, 0 false negatives. Timing meaning and limitations are documented in `docs/evaluation-report.md`. |
| W2-01 | Add observation ingestion service | `ingest.Service` accepts `collect.Collector` output, validates observations, and writes them through `core.ObservationStore`. Unit tests cover valid ingestion, invalid collector output, dependency validation, cancellation, and returned-data ownership. |
| W2-02 | Define observation store contract | `core.ObservationReader` and `core.ObservationStore` define storage-independent observation save and half-open time-window query behavior, with explicit invalid-observation and invalid-window errors. An in-memory implementation supports unit tests and later app wiring without SQLite. |
| W2-03 | Add SQLite observation store | `store.SQLiteObservationStore` appends validated observation batches atomically and queries by exact device ID and `[start, end)` windows. Tests verify persistence across reopen, deterministic ordering, ownership, validation, cancellation, concurrent access, and storage errors. |
| W2-04 | Add feature extraction model | `core.DeviceFeatures` represents per-device measurement windows, observed activity windows, distinct destinations and protocols, total bytes, and connection counts with an average per-second rate. Validation and boundary tests are implemented. Observation-to-feature extraction remains separate from this model. |
| W2-05 | Add baseline snapshot model | `core.BaselineSnapshot` represents normal destinations, byte and connection-count ranges per measurement interval, and recurring UTC activity windows per device. Source history and creation timestamps identify the snapshot context. Validation tests cover ranges and time boundaries; learning the baseline remains W2-06. |
| W2-06 | Implement baseline builder | `baseline.ExtractFeatures` summarizes normal observations and `baseline.Build` derives per-device snapshots from equal-duration features. Fixture and boundary tests verify ranges, destinations, and UTC activity hours. Initial learning rules are documented in `docs/baseline-builder.md`. |
| W2-07 | Define baseline store contract | `core.BaselineReader` and `core.BaselineStore` define current-snapshot retrieval and validated replacement with storage-independent errors. Ownership, cancellation, and current-snapshot semantics are documented in `docs/baseline-store-contract.md`; concrete storage remains W2-08. |
| W2-08 | Add SQLite baseline store | `store.SQLiteBaselineStore` implements the baseline contract with atomic per-device replacement and durable SQLite storage. Tests verify reopening, validation, ownership, cancellation, concurrent access, and error handling. Usage and schema are documented in `docs/sqlite-baseline-store.md`. |
| W2-09 | Implement first change detector | `detect.Detector` reads baselines through `core.BaselineReader` and returns evidence-backed changes for new devices, new destinations, volume spikes, and unusual UTC timing. Initial policies and limitations are documented in `docs/change-detector.md`; rule, boundary, and fixture smoke tests pass. |

## Acceptance Criteria

- `go test ./...` passes.
- Normal evaluation fixtures produce no high-risk changes.
- Changed evaluation fixtures produce at least one change for device, volume, destination, and timing deviations.
- Evaluation output includes expected-vs-detected changes and false positive/false negative counts.
- Observation and baseline storage are hidden behind interfaces.
- SQLite-backed stores can be replaced by in-memory stores in unit tests.
