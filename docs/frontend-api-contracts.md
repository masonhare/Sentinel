# Frontend API Contracts

This document identifies the initial data that the Project Sentinel frontend needs. Health, behavioral-change read, review-status, baseline inspection, historical observation, and device inventory endpoints are implemented.

## General Format

- Responses should use JSON.
- Field names should use camelCase.
- Timestamps should use ISO 8601 UTC format.
- Traffic volume should be represented in bytes.

## Health Check

The frontend needs to display whether the Sentinel service is ready.

### Proposed Endpoint

`GET /api/health`

Implemented in W3-02. Returns HTTP 200 when ready or 503 when unready; unsupported
methods return 405. Responses use `application/json` and `Cache-Control: no-store`.

### Required Data

- `service`
- `environment`
- `ready`
- `message`
- `checked`

### Example Response

```json
{
  \"service\": \"sentinel\",
  \"environment\": \"development\",
  \"ready\": true,
  \"message\": \"startup checks passed\",
  \"checked\": \"2026-09-20T21:45:00Z\"
}
```

## Behavioral Changes

The frontend needs to display behavioral changes detected by Sentinel.

### Proposed Endpoints

- `GET /api/changes`
- `GET /api/changes/{changeId}`

Implemented in W3-03. The list returns a JSON array, ordered by creation time
(earliest first), then ID. An empty store or no matches returns `[]` with HTTP 200.
The detail route returns a single object or HTTP 404 if the ID does not exist.

List filters: `deviceId`, `risk`, and `status`, combined with AND. Values are exact
and case-sensitive. Each supplied filter must have one nonblank value. Unsupported
filters, repeated values, and invalid risk/status values return HTTP 400.
Example: `/api/changes?deviceId=laptop-a&risk=medium&status=detected`.
Unsupported methods return 405; unexpected lookup failures return 500 without
exposing internal error details. Responses use JSON and `Cache-Control: no-store`.
Finding storage is currently in memory.

### Review status update (implemented W3-04)

`PATCH /api/changes/{changeId}` with `Content-Type: application/json`:

```json
{"status":"reviewing"}
```

Allowed targets: `reviewing`, `explained`, `dismissed`. An existing finding can
move to any of these targets, including reopening an explained/dismissed finding
as reviewing. `detected` is the initial detector state and cannot be set through
this endpoint. No stricter transition graph was specified by the Week 3 task.

HTTP 200 returns the complete updated change in the same format as GET. Only
status and updatedAt change. The server sets updatedAt in UTC and keeps it
increasing; identical-status retries leave the timestamp unchanged. CreatedAt,
evidence, summary, risk, and identifiers are preserved. Updates are atomic and
visible to subsequent list/detail requests. They are stored in memory and do not
survive restarting the process, even when observation/baseline SQLite is enabled.

HTTP errors: 400 for malformed/extra JSON, unknown fields or invalid/missing
status; 404 for a missing finding; 413 for bodies exceeding 4096 bytes; 415 for
unsupported content type; 503 for cancellation; 500 for unexpected update errors.
Requests accept exactly one JSON value and only the status field.

### Required Data

- `id`
- `deviceId`
- `summary`
- `evidence`
- `risk`
- `status`
- `createdAt`
- `updatedAt`

### Supported Risk Values

- `low`
- `medium`
- `high`
- `critical`

### Supported Status Values

- `detected`
- `reviewing`
- `explained`
- `dismissed`

### Example Response

```json
{
  "id": "change-001",
  "deviceId": "device-001",
  "summary": "Traffic volume increased from its normal pattern.",
  "risk": "medium",
  "status": "detected",
  "createdAt": "2026-09-20T21:30:00Z",
  "updatedAt": "2026-09-20T21:30:00Z",
  "evidence": [
    {
      "deviceId": "device-001",
      "destination": "example.com",
      "protocol": "HTTPS",
      "bytes": 4500000,
      "connections": 25,
      "observedAt": "2026-09-20T21:25:00Z"
    }
  ]
}
```

## Observations

The frontend needs historical observations for traffic charts and supporting evidence.

### Proposed Endpoint

`GET /api/observations`

Implemented in W3-05. Queries historical observations for a device across a half-open
`[start, end)` time window, with an optional case-insensitive `protocol` filter.

### Query Parameters

- `deviceId` (required): device identifier. Also accepts `device_id` as fallback.
- `start` (required): window start timestamp in RFC3339 format.
- `end` (required): window end timestamp in RFC3339 format (must be strictly after `start`).
- `protocol` (optional): filter observations by network protocol (e.g. `HTTPS`, `DNS`).

### Required Data

- `deviceId`
- `destination`
- `protocol`
- `bytes`
- `connections`
- `observedAt`

### Example Response (HTTP 200)

```json
[
  {
    "deviceId": "device-001",
    "destination": "example.com",
    "protocol": "HTTPS",
    "bytes": 4500000,
    "connections": 25,
    "observedAt": "2026-09-20T21:10:00Z"
  },
  {
    "deviceId": "device-001",
    "destination": "dns.quad9.net",
    "protocol": "DNS",
    "bytes": 1024,
    "connections": 4,
    "observedAt": "2026-09-20T21:25:00Z"
  }
]
```

Observations are returned in store order (ordered by `ObservedAt`, destination, protocol, bytes, connections).
Empty results return `[]`. Timestamps use ISO 8601 UTC (`Z`). Responses include `application/json` and
`Cache-Control: no-store`.

HTTP errors use JSON `{"error":"..."}`:
- `400 Bad Request`: missing or blank `deviceId`, missing or unparseable `start`/`end` timestamps, or invalid window where `end <= start`.
- `405 Method Not Allowed`: methods other than `GET` or `HEAD` (sets `Allow: GET, HEAD`).
- `503 Service Unavailable`: request canceled or context deadline exceeded.
- `500 Internal Server Error`: storage lookup failures.

## Device Inventory (implemented W3-06)

The frontend needs an inventory of known network devices, their recent activity, traffic volume, and active change counts.

### Proposed Endpoint

`GET /api/devices`

Implemented in W3-06. Returns known devices ordered by `deviceId` ascending, with aggregated traffic metrics and open behavioral change counts.

### Required Data

- `id`
- `deviceId`
- `name`
- `ipAddress`
- `type`
- `status`
- `lastSeen`
- `totalBytes`
- `totalConnections`
- `openChangeCount`

### Example Response (HTTP 200)

```json
[
  {
    "id": "device-001",
    "deviceId": "device-001",
    "name": "device-001",
    "ipAddress": "device-001",
    "type": "Device",
    "status": "online",
    "lastSeen": "2026-09-20T21:40:00Z",
    "totalBytes": 4501024,
    "totalConnections": 29,
    "openChangeCount": 1
  }
]
```

Devices are sorted by `deviceId` ascending. Empty stores return `[]`. Timestamps use ISO 8601 UTC (`Z`).
Responses include `application/json` and `Cache-Control: no-store`.

`openChangeCount` reflects the number of behavioral changes for the device currently in `detected` or `reviewing` status (`explained` and `dismissed` changes are excluded).

HTTP errors use JSON `{"error":"..."}`:
- `405 Method Not Allowed`: methods other than `GET` or `HEAD` (sets `Allow: GET, HEAD`).
- `503 Service Unavailable`: request canceled or context deadline exceeded.
- `500 Internal Server Error`: storage lookup failures.

## Baseline inspection (implemented W3-07)

`GET /api/baselines/{deviceId}` returns the last successfully saved current
snapshot for that exact device ID. Encode the ID as a URL path segment.

Example response (HTTP 200):

```json
{
  "deviceId": "laptop-a",
  "learnedFrom": "2026-09-21T09:00:00Z",
  "learnedUntil": "2026-09-21T10:00:00Z",
  "builtAt": "2026-09-21T10:00:00Z",
  "measurementWindow": "1h0m0s",
  "normalDestinations": ["mail.example.net", "updates.example.net"],
  "normalVolume": {"min": 7000000, "max": 7000000},
  "normalActivity": [{"start": "9h0m0s", "end": "10h0m0s"}],
  "normalConnections": {"min": 40, "max": 40}
}
```

Timestamps are ISO 8601 UTC. Duration values are Go duration strings with explicit
units. MeasurementWindow describes the interval to which byte and connection
ranges apply. Activity start/end are offsets from UTC midnight, start inclusive
and end exclusive; `24h0m0s` is the end of the day. Overnight activity is split
into separate windows. Empty destination/activity lists return `[]`.

Errors use JSON `{"error":"..."}`: 400 for a blank device ID, 404 for an absent
baseline, 405 for unsupported methods, 503 for cancellation/deadline expiry, and
500 for storage errors or invalid/mismatched stored snapshots. Responses use
`application/json` and `Cache-Control: no-store`. The endpoint retrieves data;
it does not build or replace baselines.

## Evaluation report (W3-12)

`GET /api/evaluation` returns the existing `evaluate.Report` JSON contract:
`scenarios`, `totals`, and `latencyDefinition`. Each scenario contains `name`,
`expected`, `detected`, `metrics`, and `detectionLatencyNs`. Metrics contain
`expectedChanges`, `detectedChanges`, `truePositives`, `falsePositives`, and
`falseNegatives`; findings contain `rule`, `deviceId`, and optional `destination`.
See `evaluation-report.md` for fixture and latency definitions.

The response uses `application/json` and `Cache-Control: no-store`. Successful
evaluation returns 200 even when scores contain mismatches. Execution failures
return JSON 500 without internal details; canceled/deadline-expired evaluation
returns JSON 503. Unsupported methods return JSON 405 with `Allow: GET, HEAD`.
The endpoint evaluates isolated fixtures and never changes application stores.

## Dashboard overview and effective runtime configuration (W3-09)

`GET /api/overview` aggregates stored observations into 24 hourly buckets.
The default window ends at the current UTC time. Optional `start` and `end`
must both be supplied and span exactly 24 hours; boundaries are `[start, end)`.
The JSON response contains `start`, `end`, `knownDevices`, `observedDevices`,
`openChanges`, `changesInWindow`, `devicesWithBaseline`, `totalBytes`,
`totalConnections`, and `activity` (`start`, `bytes`, `connections` per bucket).
Open changes are detected/reviewing findings across all dates; window changes
use creation timestamps. Baseline coverage counts snapshots, not confidence.
Invalid queries return 400; storage failures return generic 500; canceled or
expired requests return 503. Memory and SQLite aggregation are tested.

`GET /api/runtime` returns effective service/environment/port, duration strings,
scheduler enablement, configured collector/fixture, storage modes and CORS origins.
It omits database filesystem paths and cannot change service configuration.
Both endpoints support HEAD, use JSON and no-store, and reject other methods.

## Future Contracts

The following contracts will be added after the backend defines the necessary models:

- Device details
- Longer-range aggregated traffic history

## Questions for the Backend Team

1. Will the first API expose observations directly? (Resolved in W3-05: exposed via `GET /api/observations`).
2. Should behavioral changes support filtering by device, risk, and status?
3. Should list responses support pagination?
4. Resolved in W3-04: the frontend can update review status using PATCH.
5. Should the health route be `/api/health` or `/health`?
6. When will device and baseline models be defined? (Resolved in W3-06 and W3-07: device aggregate models in `core.DeviceTraffic` and baseline snapshots in `core.BaselineSnapshot`).
