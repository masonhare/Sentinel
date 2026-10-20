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
Findings and review annotations use SQLite when a database path is configured; otherwise they use memory.

### Review status and investigation notes (W3-04 / W5-02)

`PATCH /api/changes/{changeId}` with `Content-Type: application/json`:

```json
{"status":"explained","notes":"Confirmed scheduled backup with the device owner.","reviewedBy":"Mason"}
```

Each field is optional, but at least one must be supplied. A notes-only or
reviewer-only update preserves status. A status-only update preserves annotations.
Omitted fields remain unchanged; `notes: ""` or `reviewedBy: ""` explicitly clears
that field. Nulls, non-string values, unknown fields, and empty objects are rejected.
Notes support up to 4000 Unicode characters; reviewer identifiers support 200.
Text is preserved as submitted (including whitespace). Reviewer identity is
operator-supplied attribution, not authenticated identity.

Allowed status targets are `reviewing`, `explained`, and `dismissed`.
`detected` remains creation-only. No stricter transition graph is imposed.
The same PATCH route handles annotations; no separate notes subresource is needed.

HTTP 200 returns the complete updated finding. GET list/detail and PATCH responses
include `notes` and `reviewedBy` (empty strings when unset), and `notesUpdatedAt`
(a UTC timestamp, or null before any annotation change). The server assigns audit
times. A changed note or reviewer advances both notesUpdatedAt and updatedAt;
a status-only change advances updatedAt only. Identical-value retries are no-ops.

Updates merge atomically, including concurrent notes and status requests. Edits to
the same field use the last serialized write. Evidence, summary, risk, identifiers,
and createdAt are preserved. Detection replays preserve annotations and existing
review decisions. Built-in SQLite stores automatically add annotation columns to
older databases and persist reviews across restarts. Memory stores do not persist.

HTTP errors: 400 for invalid JSON/fields/status/annotation lengths; 404 for a missing
finding; 413 for bodies exceeding 32768 bytes; 415 for unsupported content type;
503 for cancellation; 500 for unexpected storage errors. Legacy injected reviewers
that implement status updates only return 501 for annotation requests.

To try the backend against an existing finding in PowerShell:

```powershell
$response = Invoke-WebRequest -UseBasicParsing 'http://localhost:8080/api/changes'
$findings = ConvertFrom-Json -InputObject $response.Content
$finding = $findings | Select-Object -First 1
if ([string]::IsNullOrWhiteSpace($finding.id)) { throw "No finding was selected." }
$changeId = [Uri]::EscapeDataString($finding.id)
$body = @{ notes = "Confirmed expected traffic"; reviewedBy = "Mason"; status = "explained" } | ConvertTo-Json
Invoke-RestMethod -Method Patch -Uri "http://localhost:8080/api/changes/$changeId" -ContentType 'application/json' -Body $body
Invoke-RestMethod "http://localhost:8080/api/changes/$changeId"
```

Use a running service with at least one finding. Restart it with the same SQLite
path and GET again to verify persistence. The browser notes editor is W5-07,
not part of this backend task.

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
    "status": "unknown",
    "statusReason": "No recent source-packet or discovery-response evidence.",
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


## Per-finding explanation (W5-04)

`GET /api/changes/{id}/explanation` (also HEAD) reads one stored finding and optional
current baseline, then returns an explanation without updating either store.

```json
{
  "changeId": "finding-id",
  "text": "Recorded finding ... This is a recorded deviation for review, not proof of an attack.",
  "source": "template",
  "baselineAvailable": true,
  "fallback": false
}
```

`source` is `template` or `ai`. AI responses also include `model`. If the configured
provider fails, the response uses a local template with `fallback: true` and
a controlled `fallbackReason` category. No-key operation
uses templates with `fallback: false`. AI-generated text requires human review.
No provider diagnostics or credentials are exposed. Responses are JSON/no-store.

HTTP 404 means the finding is missing; 405 means unsupported method; 500 means
storage/invalid baseline context failure; 503 means request cancellation. The
normal outer service timeout still applies. Legacy current baseline context may differ
from the detection-time baseline; finding creation time is not packet time.

Explanations are on-demand, not added to list/detail responses, and not persisted.
W5-04 also connects this endpoint to the Behavioral Analysis explanation card.
A finding selector and explicit Generate button replace the combined finding
summary. AI/model attribution, local template labels, provider fallback reasons,
loading, empty, and error states are shown. Device/finding switches cancel pending
requests and clear prior output. W5-07 retains the other triage UI enhancements. See README for optional provider
configuration, limits, and data sent externally.


### Explanation provider troubleshooting

When `fallback` is true, `fallbackReason` reports a controlled diagnostic category.
`providerHttpStatus` is included for HTTP failures. No raw provider response,
endpoint URL, or key is returned.

| Reason | Meaning |
| --- | --- |
| `provider_authentication_failed` | HTTP 401: provider rejected authentication. |
| `provider_permission_denied` | HTTP 403: key/project lacks permission or access. |
| `provider_quota_or_rate_limit` | HTTP 429: quota/rate limit; does not by itself establish which limit. |
| `provider_endpoint_or_model_not_found` | HTTP 404: check the configured endpoint and model. |
| `provider_invalid_request` | HTTP 400/422: provider rejected the request format or parameters. |
| `provider_http_error` | Another non-success HTTP response; inspect the status code. |
| `provider_invalid_response` | Reply did not satisfy the expected bounded completion format. |
| `provider_output_truncated` | Provider stopped at its output token limit. |
| `provider_refused` | Provider refused or filtered the completion. |
| `provider_timeout` | Provider deadline expired. |
| `provider_unavailable` | Network/transport failure or unclassified provider failure. |

Restart the Go process after code changes before testing these categories.

## Live baseline lifecycle (W5-10 through W5-13)

Available with the live capture launcher (`start.cmd`). Other backend modes return
`{"enabled":false,"phase":"unavailable"}` from `GET /api/live/learning`.
The existing PCAP import/training CLI and fixture evaluation remain independent.

| Route | Body | Result |
| --- | --- | --- |
| `GET /api/live/learning` | None | Phase, session, candidate profiles, immutable approved history, covered seconds, capture health, untrained identities, MAC evidence, aliases, and DNS context. |
| `POST /api/live/learning/start` | `{"mode":"demo"}` or `{"mode":"standard"}` | Starts/restarts an explicit learning period; existing active baselines remain active. |
| `POST /api/live/learning/review` | `{}` | Freezes the candidate period when at least one device is eligible. |
| `POST /api/live/learning/approve` | `{"deviceId":"192.168.1.10"}` | Approves one eligible frozen candidate; idempotent for the same candidate. |
| `POST /api/live/learning/cancel` | `{}` | Discards candidates, preserving approved profiles and history. |
| `POST /api/live/learning/link` | `{"deviceId":"192.168.1.11","target":"192.168.1.10"}` | Explicitly correlates identities with shared unambiguous observed MAC evidence. Forbidden during learning; records are retained. |
| `POST /api/live/learning/heartbeat` | `{"runId":"launcher-run"}` | Launcher-only capture coverage; requires private `X-Sentinel-Capture` token. |

Mutations return `{"ok":true}`. JSON is required, unknown fields/trailing objects
are rejected, and bodies are limited to 2048 bytes. Invalid input is 400; invalid
phase, missing capture coverage, or insufficient history is 409; unauthorized
heartbeat is 403; internal storage failure is sanitized 500; cancellation is 503.
The capture token is fresh for each launcher run and excluded from runtime APIs.
This uses the prototype's existing API access boundary; it does not add user authentication.

The learning state is durable in `live_learning_state`; approval updates the active
`baseline_snapshots` entry and version history in one SQLite transaction. Memory
mode provides the same service lifecycle for tests. `phase` is `untrained`,
`learning`, `review`, or `monitoring`; `profiles` can retain pending candidates after
other devices are approved. Status polling does not approve or retrain anything.

Snapshot objects in candidate/history and finding provenance use the core model's
existing PascalCase keys; durations are nanoseconds. Additional metadata includes
`Version`, `SampleWindows`, `ActiveWindows`, `Quality`, `TimingReady`, `MedianBytes`,
`P95Bytes`, `MADBytes`, `NormalDomains`, and `NormalProtocols`. Snapshots include
training bounds, measurement duration, destination addresses, UTC activity windows,
and volume/connection ranges. Short profiles are provisional. Timing maturity is
per device: seven days since observed activity and six days of capture coverage.

`GET /api/changes` and finding detail may include `baselineVersion` and
`detectedBaseline`. The latter is the exact saved baseline used for that finding;
retraining never changes it. New versioned profiles also contribute to finding IDs.
Explanation requests use this saved snapshot before consulting the current store;
legacy findings without a snapshot retain the existing explicitly qualified fallback.
New-device findings have no detection baseline. Review/notes updates preserve provenance.

Coverage is inferred from launcher capture-process heartbeats (not guaranteed packet
completeness), splits on restart or gaps, and is retained for thirty days. Only
fully covered, settled, equal-duration buckets are compared. The final active
bucket remains queued for analysis if traffic then goes idle. Candidate learning
tracks covered idle intervals separately; active intervals supply median/P95/MAD.
The volume rule remains `observed > 3 * active-window P95`.

MAC/DHCP evidence supports explicit identity links, not authenticated identity or
silent automatic merging. Correlated plaintext UDP DNS A/AAAA responses may map a
new address to an exact approved domain only for the same client during its TTL.
Matching resolver, client port, transaction ID, question, and time are required;
unsolicited, expired, unrelated, or malformed answers are ignored. No broad domain
wildcards, TCP/encrypted DNS, or IPv6 extension-chain DNS parsing are implemented.
Passive context is bounded (4096 IP identities, four MACs per identity, 10000 DNS
bindings); observations and approved history persist independently.
## Removed unfinished integration

The withdrawn router setup and source-selection API have been removed. Desktop startup no longer reads router-source preferences. Existing standalone flow collection is unchanged.

## W5-14: Evaluation UI removed

The operational website does not render the controlled fixture report and does not automatically call GET /api/evaluation. This endpoint and the evaluation CLI remain developer regression tools. Device views use stored observations, baselines, and findings; no unlabeled live traffic is presented as detection accuracy.

## W5-15: Observed device identity

`GET /api/devices` now uses persisted live identity evidence for `name` (IP fallback), optional `nameSource`, `mac` (only one observed address), and `macAddresses` (all retained observed addresses). Device IDs and IP addresses are unchanged. No hostnames or MAC addresses are guessed. Hostnames come from DHCP option 12 and mDNS/LLMNR address answers matching the sender's IP, not queried website names. This metadata is available when the desktop live metadata collector is active; imported history without identity evidence retains its fallback values.

## W5-16: Local identity enrichment

`GET /api/devices` additionally returns optional `vendor`, `openPorts`, and
`identificationChecked`. `type` may contain a qualified service-derived profile.
`nameSource` can be `local-host`, `reverse-dns`, `mdns-query`, `upnp` or `manual`,
in addition to passive sources. An empty/unknown name still falls back to the IP.
`POST /api/live/learning/label` accepts `{ "deviceId": "192.168.1.55", "name": "Office printer" }`;
an empty name removes the override. Labels require an observed identity and persist
in the live learning state. They never change the stable device ID or baseline keys.
Offline IEEE MA-L lookup is omitted for ambiguous MAC evidence; private/randomized
addresses have an explicit marker. Manufacturer and service hints are not models.

## W5-17: Browser view persistence

Page, selected device, filters, searches, windows, draft queries, selected findings,
expanded sections and explicitly generated explanations use browser-local view storage.
Scroll positions use session storage. Loading/error flags and running requests are not
restored. Explicit actions are never automatically replayed by a browser refresh.

## W5-18: Separate local discovery inventory

`GET /api/discovery` reports built-in `engine`, `available`, `stage`, `error`, `hosts`, and `scope`. `GET /api/devices` merges active-discovery identities without creating observation rows, bytes, or connection counts. Discovery-only devices carry `inventorySource: "active discovery"`; their timestamp reflects discovery, not a captured packet. Old discovery-only records become `unknown` after 15 minutes without a successful rescan.

## W5-19: Native device identification

An optional `identification` object exposes `category`, `group`, `manufacturer`, `model`, `confidence`, and an `evidence` array. Confidence labels describe the source: `local system`, `advertised`, `corroborated`, `hostname inference`, `service inference`, or `unknown`. Generic legacy inventory remains compatible; unknown metadata does not become an invented product.

The `fingerprint` metadata object now contains native HTTP/SSH services, UPnP/IPP model/manufacturer, DNS-SD advertisements, local hardware category and evidence. External scanner execution, OS-match estimates, CPE matching and installation prompts have been removed. Raw interface vendor remains the separate `vendor` field. Device IDs, manual labels, saved observations, baseline versions and findings are retained. Frontend Laptop/IoT filters use `identification.group`.
### W5-20 — Address grouping hints

`GET /api/devices` preserves address-specific rows and adds optional `identityGroup`,
`relatedAddresses`, and `sharedMacAddresses`. Grouping is a display hint based on
endpoint MAC evidence, not an identity merge or physical-device guarantee. Broadly
shared MACs and conflicting IPv4 identities are not automatically grouped. The
Devices view hides unspecified addresses, can toggle grouped/raw rows, retains
address links, and exposes name sources. Group counts are probable devices;
stored observation/baseline/finding IDs and dashboard address totals are unchanged.

### W5-06 — Behavioral summary reports

`GET /api/reports/summary` reads current configured stores without modifying them.
Parameters: optional paired `start`/`end` RFC3339 timestamps (inclusive/exclusive),
and `format=json|markdown` (JSON default). Omit both dates for the last 24 hours.
Invalid, duplicate or unknown query parameters and periods longer than 366 days
return 400. Other methods return 405. Failed store reads return 500; cancellation
returns 503. Reports are `Cache-Control: no-store`. Markdown uses UTF-8 and an
attachment filename; network/analyst text is escaped for Markdown.

JSON schema version 1 contains `generatedAt`, `start`, `end`, `executiveSummary`,
`totals`, `resolution`, `inventory`, `findings`, and `limitations`. Totals count
observed address identities, bytes, observations, collector-reported connections,
current-baseline coverage and findings by risk. Resolution counts current detected,
reviewing, explained, dismissed and annotated findings in the creation-time cohort;
closedPercent is explained+dismissed divided by cohort size (0 for an empty cohort).
It is not a count of transitions that occurred during that period.

Inventory contains identities with observations in the requested period, current
name/source when available, first/last observation, protocols, destinations and
optional baseline/drift. Baseline references include version, build/training times,
measurement duration, quality, normal upper byte volume and `builtAfterPeriod`.
Drift lists exact destinations/protocols absent from the current baseline and the
highest recorded byte total in complete UTC-aligned measurement buckets within
the selected period. Protocol comparison is unavailable for old profiles without
protocol metadata. A ratio is omitted if no comparable bucket exists or baseline
upper volume is zero. No unobserved bucket is counted as zero, capture coverage is
not established, and destination differences do not rerun domain-aware detection.
Findings retain current notes/reviewer and detection-baseline version if recorded.

The CLI `go run ./cmd/report-summary` queries this API and renders the same JSON
schema as Markdown or formatted JSON. It supports `-url`, `-start`, `-end`,
`-format`, `-out`, and `-timeout`. Reports use the service's active store, so no
separate CLI database is created. API or validation failure does not create an export file; existing
files are not overwritten. Large exports are capped at 64 MiB by the CLI.

### W5-21 — Address counts and confirmed network reset

The dashboard uses `overview.observedDevices / overview.knownDevices`, labeled
**Observed / Known Addresses**, and `devicesWithBaseline / knownDevices`, labeled
**Address Baseline Coverage**. These legacy API field names still mean traffic
address identities. Active discovery can add inventory-only identities; probable
device-group counts are separately computed with the Devices view's grouping.

`POST /api/network/reset` is available only for live desktop capture. Requests
must arrive from loopback with a localhost/loopback Host, `Content-Type:
application/json`, `X-Sentinel-Reset: network`, and exactly one JSON object:
`{"confirmation":"RESET NETWORK"}`. Unknown fields, trailing JSON and incorrect
confirmation are rejected. A supplied browser Origin must match the request Host;
normal CORS policy also applies. Other methods return 405; untrusted request origin
or remote clients return 403; missing media/header returns 415; malformed
confirmation returns 400; unavailable capture mode returns 409.

Success returns 200 with `resetAt` (RFC3339 cutover time) and a message. Failure
returns 500 without internal database details. SQLite clears observations, import
fingerprints, baselines, findings and learning state in one transaction; the new
empty learning state retains only the reset boundary. Mixed database stores are
rejected before deletion. Memory stores are also supported. The app serializes
reset against analysis and streaming writes, clears pending analysis and alert
deduplication, and filters buffered pre-reset observations/metadata. Packet capture
keeps its reader offset; it does not replay the old capture file. The current
second is excluded to avoid mixed pre/post-reset buckets. The boundary survives
restart. Discovery checks it on the next scan and refreshes its probe cache.

The website requires typed confirmation, keeps the destructive action disabled
until the phrase matches, clears network-specific view drafts and selections,
and reloads Dashboard after success. Capture files/logs/exports/other databases
and credentials are outside the reset scope. This is logical deletion and does
not promise secure disk erasure. Newly collected/discovered records can appear
immediately afterward; fresh baseline learning requires another explicit action.

### W5-22 — Current local identity versus address history

`GET /api/devices` adds `currentLocalHost`, `historicalMacAddresses` and
`identityWarnings`. For addresses currently assigned to this computer, the MAC
comes from the OS interface list. Older frame associations remain historical.
Native fingerprints persist `localMac` when the probe targets an OS-assigned
address. Legacy OS-identified records may join that local-interface group only
when MAC evidence matches and no conflicting endpoint MAC remains after excluding
shared/proxy evidence. Names alone and incidental appearances of a local MAC do
not establish membership. Former local assignments use `historical-local-host`
and `historical local system` confidence to avoid claiming a current assignment.

Many IPv6/privacy or past DHCP addresses alone no longer classify a MAC as a
bridge/proxy. That warning requires repeated co-occurrence with multiple distinct
endpoint MACs. Generic multiple-IPv4 matches remain review candidates. The grouped
view chooses the OS-current IPv4 address as primary and prefixes history warnings
with their source address. Current and historical MACs are displayed separately.
Address-based traffic/review totals are preserved and may include prior IP users.

Classification objects can include `reason`. Unknown entries explain that no
supported type/model evidence was obtained, or that no active probe has completed.
A generic hostname or NIC vendor alone does not establish a product category.

## Device taxonomy and presence (W5-23)

`identification.group` is one of `Computers`, `Mobile devices`, `Network equipment`,
`Printers & scanners`, `Media & entertainment`, `Storage & servers`, `IoT`,
`Unknown`. `identification.category` is a more specific evidence-supported type.
Android hostname inference does not establish phone versus tablet/TV. IoT is not
a catch-all for non-laptops. Findings are a separate filter from category.

UPnP device descriptions supply `fingerprint.deviceType`. DNS-SD HomeKit
advertisements may include `categoryHint`, the device's advertised `ci` value.
Hints can describe virtual accessories and bridges, not verified physical models.
The mapping follows [Homebridge HAP category definitions](https://developers.homebridge.io/HAP-NodeJS/enums/Categories.html).

Device `status` values:

- `online`: a captured packet sent by the address or positive local discovery
  response within six minutes, or OS evidence of a currently assigned active local
  interface. Historical imports and destination-only traffic do not qualify.
- `inactive`: previous positive evidence is older than six minutes; displayed as
  **Not recently seen**. No offline conclusion is implied.
- `unreachable`: at least two unsuccessful checks, the latest within six minutes
  and newer than positive evidence; displayed as **Not responding**. Devices may
  be asleep or block probes. This is not a verified power-off signal.
- `unknown`: no source-packet/reply evidence; displayed as **Unverified**.

`statusReason` explains the current result. Optional `lastTrafficAt`,
`lastRespondedAt`, `presenceCheckedAt` are ISO UTC timestamps. `lastSeen` remains
historical activity information, not a liveness assertion. Grouped device rows
prefer an online member and combine the latest presence timestamps. Discovery
checks run approximately every five minutes; UI data updates on Refresh or the
existing 30-second auto-refresh setting. No new traffic is invented for discovery.

## Lightweight investigation summaries (W5-24)

`GET /api/changes?view=summary` accepts the existing exact `deviceId`, `risk`, and
`status` filters. It preserves list ordering and finding identity/status/timestamps,
but returns empty `evidence`, empty annotation strings and no detection baseline.
It is explicitly a list view, not a full finding record. Obtain complete evidence,
notes and detection context from `GET /api/changes/{id}`. The default full list
contract is unchanged. Unknown/duplicate/blank filters and unsupported views return
400. Both native stores avoid decoding or cloning evidence in summary mode.

`GET /api/observations/summary?deviceId=...&start=...&end=...` accepts one nonblank
exact device ID and RFC3339 timestamps with start < end. Results include `deviceId`,
`start`, `end`, total `observations`, `bytes`, `connections`, `uniqueDestinations`,
`protocols` and `destinations`. Each bucket has `name`, `observations`, `bytes`,
`connections`. Protocols sort by name; destinations sort by bytes descending, then
name ascending and are limited to the top 50. Totals cover all matching records,
not only those top destinations. The historical interval is [start,end); no
observations are fabricated, and errors never substitute zero totals.

GET/HEAD are accepted; other methods return 405. Invalid/unknown/duplicate inputs
return 400, canceled reads 503 and storage failures 500. Empty results have zero
totals and empty arrays. SQLite reads the grouped totals in one consistent
transaction; memory uses the same selection/ranking semantics.

Frontend labels use **Open findings** for findings in detected/reviewing status.
`openChangeCount` and `openChanges` remain unchanged API names. Alerts renders only
25 metadata rows at a time; selecting one loads its full record. Analysis uses
activity summaries and a 50-option paged/searchable explanation selector. Network
details show eight top-destination rows per page and state that group totals and
selected-address activity cover different scopes.

## Live LAN inventory scope (W5-25)

In launcher-managed desktop capture (`PCAPStream` with a capture token), the API
scopes `/api/devices`, `/api/changes` list views and `/api/overview` to active
prefixes on the selected capture interface. Inventory and open-finding counts
therefore exclude off-LAN identities consistently. The capture mapper uses that
same boundary for new observations and source metadata. An empty active scope is
fail-closed. Unspecified/multicast/loopback and IPv4 network/broadcast addresses
are not host identities; IPv4 /31 and /32 host links remain representable.

Private addressing alone does not prove LAN membership. Conversely, a globally
routable IPv6 address inside the actual LAN prefix is a local host. Public Internet
peers remain `destination` values on local-device observations and findings; they
are not additional inventory devices. Explicit historical observation, finding
lookup and report APIs retain their historical scope. This filter does not delete
or rewrite legacy records. Restart the launcher when moving to another adapter or
LAN so its capture/interface scope is selected again.
