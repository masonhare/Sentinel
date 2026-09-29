# Week 3 Kanban

Week 3 connects the core behavioral analysis loop to external and user-facing boundaries: expose HTTP REST APIs for health, behavioral changes, observations, devices, and baselines; enable analyst triage workflows; integrate the React frontend dashboard; and introduce live network collection adapters beyond static fixtures.

## Goal

Provide HTTP API access to Sentinel's observations, baselines, and behavioral changes, enable analyst triage workflows, connect the frontend dashboard, and establish the live network collection pipeline.

## Priority guidance

Suggested Jira priorities reflect dependencies and impact on the Week 3 working
API/dashboard milestone. They do not change task status or update Jira itself.

- **Highest — W3-01:** The HTTP server is the prerequisite for the planned endpoints and frontend connection.
- **High — W3-02 through W3-06:** Establish service readiness, findings, review actions, observations, and device data needed by the dashboard.
- **High — W3-08 and W3-09:** Verify API behavior and connect the user interface. Add contract tests as endpoints become available; integrate the frontend incrementally.
- **High — W3-13 (Done):** Prevent silent loss of persistence when a configured database fails to initialize.
- **Medium — W3-07:** Expose baseline details after the primary observation and finding endpoints.
- **Medium — W3-10 and W3-11:** Extend the fixture-based application to live collection and repeated analysis after the single-cycle behavior and measurement-window requirements are established. These remain important Week 3 goals.
- **Low — W3-12:** Additional evaluation access is lower priority because a working CLI JSON report already exists.

Priority is not execution order: dependent tasks must wait for their prerequisites.
For example, review updates build on change lookup, and frontend integration needs
usable endpoints. The completed W3-13 priority records its importance, not remaining work.

## Backlog

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W3-07 | Medium | Implement baseline inspection API | `GET /api/baselines/{deviceId}` returns current baseline snapshot (destinations, volume ranges, activity windows) for UI comparison. |
| W3-08 | High | Add API integration and contract tests | End-to-end HTTP tests verify JSON structure, error handling, cancellation, and alignment with `docs/frontend-api-contracts.md`. |
| W3-09 | High | Connect frontend dashboard to backend API | Frontend React app replaces static mocks with live backend endpoints for health, overview metrics, devices, and change review. |
| W3-10 | Medium | Design live network collection adapter | `collect.PacketCollector` or flow log adapter captures network metadata from test router/interface, implementing `collect.Collector`. |
| W3-11 | Medium | Implement periodic analysis scheduler | Configurable background loop in `App` runs collection, storage, and detection at regular measurement intervals. |
| W3-12 | Low | Add evaluation export and metrics API | `GET /api/evaluation` or CLI export delivers fixture scoring and detection latency metrics over HTTP. |

## Ready

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W3-01 | Highest | Add HTTP server skeleton and routing | Application starts an HTTP server on configured port with graceful shutdown, timeout handling, and CORS support. |
| W3-02 | High | Implement health check endpoint | `GET /api/health` returns service readiness, environment, and check timestamp matching contract. |
| W3-03 | High | Implement behavioral changes API | `GET /api/changes` and `GET /api/changes/{id}` return detected changes with filtering by device, risk, and status. |
| W3-04 | High | Implement change triage status endpoint | `PATCH /api/changes/{id}` updates workflow status (`reviewing`, `explained`, `dismissed`) with validation and audit timestamps. |
| W3-05 | High | Implement observations query API | `GET /api/observations` allows querying historical observations by device ID and `[start, end)` time window. |
| W3-06 | High | Implement device inventory API | `GET /api/devices` returns known devices, last seen timestamps, traffic totals, and open change counts. |

## Done

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W3-13 | High | Report configured database initialization failures instead of silently using memory | `app.New` returns an error when either configured SQLite store cannot initialize. Startup stops with a clear error, partially opened connections are released, and memory remains the default when no database path is configured. `App.Close` releases application-owned stores. Tests and build pass. |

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
- `docs/kanban/week-3.md`

Jira issue key: not yet recorded. W3-13 is the repository task identifier; this document does not create or update a Jira issue.

## Acceptance Criteria

- `go test ./...` passes.
- HTTP server starts with `cmd/sentinel` and handles graceful termination.
- HTTP endpoints match `docs/frontend-api-contracts.md` JSON shapes.
- Behavioral change status transitions are validated and persisted.
- Observations and baselines are queryable by device identifier and window.
- In-memory and SQLite-backed configurations are supported behind storage interfaces.
- Frontend can toggle between mock data and backend API.
