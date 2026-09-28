# Week 3 Kanban

Week 3 connects the core behavioral analysis loop to external and user-facing boundaries: expose HTTP REST APIs for health, behavioral changes, observations, devices, and baselines; enable analyst triage workflows; integrate the React frontend dashboard; and introduce live network collection adapters beyond static fixtures.

## Goal

Provide HTTP API access to Sentinel's observations, baselines, and behavioral changes, enable analyst triage workflows, connect the frontend dashboard, and establish the live network collection pipeline.

## Backlog

| ID | Task | Outcome |
| --- | --- | --- |
| W3-07 | Implement baseline inspection API | `GET /api/baselines/{deviceId}` returns current baseline snapshot (destinations, volume ranges, activity windows) for UI comparison. |
| W3-08 | Add API integration and contract tests | End-to-end HTTP tests verify JSON structure, error handling, cancellation, and alignment with `docs/frontend-api-contracts.md`. |
| W3-09 | Connect frontend dashboard to backend API | Frontend React app replaces static mocks with live backend endpoints for health, overview metrics, devices, and change review. |
| W3-10 | Design live network collection adapter | `collect.PacketCollector` or flow log adapter captures network metadata from test router/interface, implementing `collect.Collector`. |
| W3-11 | Implement periodic analysis scheduler | Configurable background loop in `App` runs collection, storage, and detection at regular measurement intervals. |
| W3-12 | Add evaluation export and metrics API | `GET /api/evaluation` or CLI export delivers fixture scoring and detection latency metrics over HTTP. |

## Ready

| ID | Task | Outcome |
| --- | --- | --- |
| W3-01 | Add HTTP server skeleton and routing | Application starts an HTTP server on configured port with graceful shutdown, timeout handling, and CORS support. |
| W3-02 | Implement health check endpoint | `GET /api/health` returns service readiness, environment, and check timestamp matching contract. |
| W3-03 | Implement behavioral changes API | `GET /api/changes` and `GET /api/changes/{id}` return detected changes with filtering by device, risk, and status. |
| W3-04 | Implement change triage status endpoint | `PATCH /api/changes/{id}` updates workflow status (`reviewing`, `explained`, `dismissed`) with validation and audit timestamps. |
| W3-05 | Implement observations query API | `GET /api/observations` allows querying historical observations by device ID and `[start, end)` time window. |
| W3-06 | Implement device inventory API | `GET /api/devices` returns known devices, last seen timestamps, traffic totals, and open change counts. |

## Done

None

## Acceptance Criteria

- `go test ./...` passes.
- HTTP server starts with `cmd/sentinel` and handles graceful termination.
- HTTP endpoints match `docs/frontend-api-contracts.md` JSON shapes.
- Behavioral change status transitions are validated and persisted.
- Observations and baselines are queryable by device identifier and window.
- In-memory and SQLite-backed configurations are supported behind storage interfaces.
- Frontend can toggle between mock data and backend API.
