# Week 5 - Behavioral Evaluation, Operational Alerting, and Explainability

## Overview

Week 5 elevates Project Sentinel from local capture validation and durable storage
toward active operational awareness, empirical validation, and actionable explainability.
The objective is to address the core research question framed in `Sentinel.pdf`:
*Can historical behavioral analysis make significant changes in a small network easier to
identify and understand than conventional network monitoring alone?*

Week 4 delivered local PCAP import, configurable collection sources, durable findings
and review persistence in SQLite, baseline training from stored observations, replay
deduplication, and release smoke checks. Week 5 builds directly upon this foundation
by executing the multi-day comparative evaluation experiment, adding analyst investigation
notes to triage workflows, dispatching operational alerts (such as webhooks) on high-risk
detections, introducing an optional decoupled AI/LLM explanation component for translating
evidence into plain language, establishing continuous streaming collection, and expanding
frontend review and audit capabilities.

### Current semester scope

The current demonstration follows the desktop pipeline: collect traffic visible to
its capture source, show observed-device inventory, learn and approve baselines,
detect changes, and investigate findings. Passive inventory does not establish
visibility of every device's internet traffic. Keep W5-10 through W5-13 as core or
supporting work. W5-14 restores this focused desktop experience.

Docker packaging is planned for the end of the semester, with host-specific capture
permissions and platform validation. Docker portability does not itself provide
whole-network visibility. Mobile collection belongs to next semester. Router-based
whole-network integration was withdrawn and removed; it is
not a prerequisite for demonstrating the desktop behavioral-analysis pipeline.

## Prioritization Rationale

- **Highest — W5-01 (Multi-Day Baseline Evaluation and Comparative Experiment):**
  Directly evaluates the core research question in `Sentinel.pdf` (Section 6 & 7),
  empirically comparing raw/current monitoring against historical behavioral baseline
  analysis across multi-day datasets while measuring accuracy, false-positive/negative
  rates, detection latency, and query performance as historical data scales.
- **High — W5-02 (Analyst Investigation Notes and Triage Annotations) & W5-03 (Operational Alert Dispatcher):**
  Completes the human operator loop. Operators need to persist *why* an anomaly was
  explained or dismissed (audit notes), and small-network administrators cannot monitor
  dashboards 24/7, requiring event-driven notifications (HTTP webhooks / structured logs)
  when high-risk deviations occur.
- **Medium — W5-04 through W5-07 (AI Explanation, Continuous Streaming, Audit Reporting, Frontend Explainability UI):**
  - **W5-04:** Delivers the optional AI/LLM natural-language explanation engine specified
    in `Sentinel.pdf` (Section 8), strictly decoupled as an evidence consumer.
  - **W5-05:** Enables continuous streaming ingestion (FIFO named pipes / live sockets /
    directory watching) so captures don't require manual file stops and restarts.
  - **W5-06:** Generates periodic behavioral audit reports (Markdown/JSON) summarizing
    network deviations, baseline drift, and review outcomes for small-office stakeholders.
  - **W5-07:** Connects the frontend to investigation notes, baseline drift comparisons,
    and AI explanations.
- **Low — W5-08 (Draft Week 6 Implementation Plan):**
  Maintains project planning continuity for subsequent deployment packaging, role/auth
  boundaries, and high-throughput benchmarking without blocking Week 5 implementation.

Priority is not execution order: tasks with storage or API dependencies (such as frontend
notes UI) build upon core backend primitives (such as change store schema updates).

## Backlog

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W5-07 | Medium | Enhance frontend triage UX with notes, baseline comparison, and explanations | The dashboard review experience provides an inline notes editor, baseline-vs-observed metric comparisons, reuse of the W5-04 explanation card in review workflows, and visual notification status indicators. |
| W5-08 | Low | Draft Week 6 Implementation Plan | `docs/kanban/week-6.md` defines the next milestone: production packaging (containerization/systemd), access control/authentication boundaries, high-throughput capture benchmarking, and final release readiness. |


## Ready

None

## In Progress

None

## Done

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W5-21 | High | Clarify address/device counts and add confirmed fresh-network reset | Dashboard labels distinguish stored address identities from probable device groups. Settings can clear the active live network database after typed confirmation, with transactional SQLite deletion and a durable packet cutover boundary. |
| W5-26 | High | Keep capture heartbeats responsive during baseline calculations | Historical profile reads run outside the live metadata lock, reuse inventory reads and index DNS correlation. Concurrent cancel/reset invalidates stale results; capture coverage still requires genuine launcher heartbeats. |
| W5-27 | High | Allow confirmed network reset through the local website proxy | Trust explicitly configured loopback website origins when the development proxy rewrites the backend Host; retain loopback access, reset header and typed confirmation checks. |
| W5-28 | High | Organize live baseline learning around local devices | Reuse Devices-page identity groups and names, nest separate IPv4/IPv6 profiles with independent approvals, count local device groups needing training, and enforce the capture LAN boundary during candidate building and approval. |
| W5-29 | High | Correlate IPv4 and IPv6 endpoints despite mixed frame MACs | Corroborate observed MACs with modified EUI-64 IPv6 interface identifiers, require an unambiguous IPv4 association, retain conflicting histories and reuse a grouped address's discovered hostname. |
| W5-30 | High | Broaden reusable device classification and rank independent identity evidence | Evaluate advertised roles/models, protocol services, response text and qualified name patterns deterministically; add an embedded fingerprint library, scanner/multifunction categories and retained UPnP friendly-name evidence. |
| W5-25 | High | Keep live device inventory inside the capture LAN | Scope live attribution, source metadata, device/finding lists and overview counts to selected active interface prefixes. Keep Internet peers as destinations, not local devices, and preserve explicit historical queries. |
| W5-24 | High | Speed up investigation pages and standardize finding terminology | Load finding metadata instead of full evidence, paginate alerts and explanation choices, aggregate device activity in SQLite, and replace unbounded network details with a compact paged panel. Use Open findings consistently. |
| W5-23 | High | Device taxonomy and evidence-based presence | Separate computers, mobile devices, infrastructure, printers/scanners, media, storage/servers, IoT and unknowns; filter subtype and findings independently; replace perpetual online status with expiring source-packet/reply evidence and qualified no-response states. |
| W5-22 | High | Repair DHCP/privacy-address grouping and separate current identity from historical evidence | Use OS-assigned local interfaces to group verified local-host address history, avoid classifying a MAC as a proxy solely because it has many addresses, retain older MAC associations with warnings, and explain unknown device classifications. |
| W5-06 | Medium | Build network behavioral audit and summary report generator | `GET /api/reports/summary` and `cmd/report-summary` export Markdown/JSON for explicit historical periods or the last 24 hours, covering observed inventory, comparable current-baseline drift, finding risk/status, and current review outcomes. |
| W5-18 | High | Add built-in local subnet discovery | Native ICMP/Windows ARP sweep, separate discovered inventory and built-in HTTP/SSH/UPnP evidence, with scope/phase diagnostics. No external scanner dependency. |
| W5-19 | High | identify device categories/models from native evidence | Read IPP printer models, mDNS service/TXT model advertisements and local hardware/chassis information; classify product-family hostnames with evidence, display model/category/confidence, and connect Laptop/IoT filters to the classifications. |
| W5-20 | High | Audit duplicate address identities and identification provenance | Group probable IPv4/IPv6 pairs using endpoint MAC evidence, flag shared bridge/proxy MACs and ambiguous IPv4 matches, preserve address histories, and expose identification sources. |
| W5-16 | High | Enrich observed device identity with local discovery and manual labels | Bounded on-link neighbor, reverse-DNS, mDNS-PTR, UPnP and service checks; offline IEEE manufacturer lookup; persistent labels and clearly qualified device-type hints. |
| W5-17 | High | Restore website view state after refresh and navigation | Persist active page/device, filters, time window, searches, open detail sections, explanation selection, query forms and scroll positions without replaying actions. |
| W5-14 | High | Remove unfinished setup and fixture reports from operational screens | Desktop startup/dashboard cleanup plus removal of fixture evaluation UI and automatic evaluation requests; controlled scoring remains a developer regression tool and is not presented as live accuracy. |
| W5-15 | High | Connect baseline devices to detail pages and expose observed network identity | Baseline card and history names open the matching device detail page. Inventory and detail APIs expose captured MAC evidence and hostnames advertised through DHCP, mDNS, or LLMNR, with persistent identity evidence and IP fallback when no name is observed. |
| W5-10 | High | Add website-controlled live baseline learning and approval | Durable learning, candidate review, explicit approval, monitoring, and controlled relearning; per-device sufficiency and progress shown on the dashboard. |
| W5-11 | High | Track capture coverage and comparable robust baseline measurements | Fixed time buckets, recorded capture coverage, exclusion of incomplete/unobserved windows, percentile-based volume profiles, and provisional timing detection. |
| W5-12 | High | Preserve baseline versions and finding provenance | Immutable approved profiles and exact detection-baseline context remain available after retraining and restart. |
| W5-13 | Medium | Add conservative device identity and destination context | Observed MAC/IP associations and DNS evidence support reviewable device aliases and domain-aware destination comparisons without silently trusting unrelated endpoints. |
| W5-01 | Highest | Implement multi-day evaluation suite and comparative experiment | Delivered automated multi-day simulation suite, baseline drift tolerance, scaling benchmark across 1/7/14/30-day horizons, and comparative experiment contrasting raw monitoring against behavioral analysis with CLI (`cmd/evaluate-benchmark`) and JSON artifacts. |
| W5-02 | High | Add analyst investigation notes and review annotations | Implemented atomic partial status/notes/reviewer updates, camelCase API fields, backward-compatible SQLite annotation migration and persistence, replay preservation, and memory/SQLite/API regression coverage. |
| W5-03 | High | Implement operational alerting and webhook notification dispatcher | Implemented thread-safe operational alert dispatcher supporting stdout structured JSON logs and outbound HTTP webhooks, minimum risk filtering (`SENTINEL_ALERT_MIN_RISK`), deduplication cooldown (`SENTINEL_ALERT_COOLDOWN`), escalation bypass, status reopening bypass, and non-blocking timeout resilience (`SENTINEL_ALERT_TIMEOUT`). |
| W5-04 | Medium | Add optional AI natural language explanation service | Implemented per-finding explanation API, deterministic evidence templates, optional configured chat-completions adapter with bounded prompts and deadlines, labeled local fallback, connected Behavioral Analysis explanation card, and provider/API/configuration regression tests. |
| W5-05 | Medium | Implement continuous streaming collection pipeline | Delivered continuous streaming packet collection (named pipes/FIFOs, live readers, file tailing) and live NetFlow v5 UDP listener daemon with bounded in-memory aggregation buffers, cadence flushes, and graceful cancellation draining. |
| W5-09 | High | Complete growing-PCAP capture integration on Windows | Added automatic active Wi-Fi/Ethernet selection and a dumpcap capture script, wired streaming regular files to tail mode, preserved partial PCAP writes, prevented duplicate scheduled persistence, and accumulated stored measurement-window evidence for ongoing detection. Added adapter-selection, memory/SQLite, and partial-write/cancellation tests plus Windows demo commands. |

---

### W5-01 task details

Description: Implement an automated multi-day evaluation framework and comparative experiment suite executing the evaluation phases defined in `Sentinel.pdf`.

Acceptance criteria:

- Simulates multi-day network activity (Phase 1: establishing baseline over multiple days; Phase 2: introducing controlled changes on subsequent days).
- Runs the comparative experiment described in `Sentinel.pdf`: evaluates what an operator sees with raw/current network monitoring (simple bandwidth/connection counts) versus historical behavioral analysis (baseline deviation alerts).
- Computes empirical metrics: device identification accuracy, change detection accuracy, false positive rate, false negative rate, detection latency, and query latency as historical observation volume scales (e.g., 1 day vs. 7 days vs. 30 days of data).
- Generates a comparative benchmark report (CLI output and JSON artifact) validating the core thesis of the project.
- Tests cover scenario generation, metric computation, baseline drift handling, and benchmark repeatability.

Files expected:

- `internal/evaluate/multiday.go`
- `internal/evaluate/multiday_test.go`
- `internal/evaluate/comparative.go`
- `internal/evaluate/comparative_test.go`
- `cmd/evaluate-benchmark/main.go`
- `docs/evaluation-report.md`
- `docs/kanban/week-5.md`

### W5-02 task details

Description: Support analyst investigation notes and audit annotations on behavioral change records across storage layers and HTTP APIs.

Acceptance criteria:

- Extends `core.BehavioralChange` with `Notes string` and `ReviewedBy string` while maintaining backward compatibility with existing databases and JSON schemas.
- Implements atomic update capabilities in SQLite (`store.SQLiteChangeStore`) and in-memory stores (`store.ChangeMemoryStore`) that update triage status, notes, or reviewer independently or together without clobbering other fields.
- Provides `PATCH /api/changes/{id}` endpoint accepting partial updates: status transitions, note additions/edits, and reviewer identity.
- Preserves audit trails: re-running evaluation replays or detector cycles on existing change IDs updates detection metadata (timestamps, risk, confidence) but preserves analyst review status, notes, and reviewer annotations.
- Tests verify note persistence across store implementations, API contract handling, partial updates, and replay preservation.

Files expected:

- `internal/core/types.go`
- `internal/store/memory_change.go`
- `internal/store/sqlite_change.go`
- `internal/store/sqlite_change_test.go`
- `internal/httpapi/changes.go`
- `internal/httpapi/changes_test.go`
- `internal/app/app.go`
- `internal/app/app_test.go`
- `docs/kanban/week-5.md`

### W5-03 task details

Description: Implement an operational alert dispatcher that translates high-risk behavioral changes into actionable external notifications (such as webhooks and structured logs).

Acceptance criteria:

- Configurable notification channels: stdout structured logging (`LogSink`) and external HTTP webhooks (`WebhookSink`).
- Minimum risk threshold filtering (`SENTINEL_ALERT_MIN_RISK`): defaults to `high` (dispatching high and critical alerts; ignoring low and medium).
- Deduplication and rate-limiting: maintains state to avoid alert spamming for the same device/change within a cooldown window (`SENTINEL_ALERT_COOLDOWN`, default 1h).
- State-aware dispatching: if an existing finding's risk increases (e.g. from medium to high/critical) or status transitions from resolved back to detected, immediately bypasses cooldown to dispatch an escalation notification.
- Resilient non-blocking operation: webhook timeouts (`SENTINEL_ALERT_TIMEOUT`, default 5s) and network failures log warnings without failing or halting the detection cycle.
- Tests cover webhook payload serialization, risk filtering, deduplication cooldown, escalation bypass, and timeout resilience.

Files expected:

- `internal/alert/alert.go`
- `internal/alert/sink.go`
- `internal/alert/dispatcher.go`
- `internal/alert/dispatcher_test.go`
- `internal/config/config.go`
- `internal/app/app.go`
- `internal/app/app_test.go`
- `docs/kanban/week-5.md`

### W5-04 task details

Description: Implement an optional, decoupled AI/LLM explanation service that translates structured finding evidence into human-friendly explanations, strictly fulfilling `Sentinel.pdf` Section 8.

Acceptance criteria:

- Service is completely optional and downstream: core detection and scoring operate with zero AI dependencies; Sentinel functions fully with AI disabled.
- Explanation engine defines an interface (`explain.Explainer`) accepting `core.BehavioralChange` and baseline context, returning a concise plain-English explanation.
- Deterministic template fallback: when no external LLM API key (`SENTINEL_LLM_API_KEY`) is configured, a rule-based template synthesizer produces clear, human-readable explanations based on observed evidence diffs.
- LLM provider integration: when configured with an API key and model endpoint (e.g., Gemini or OpenAI-compatible endpoint), constructs a focused prompt with evidence bounds, enforcing strict anti-hallucination constraints (explaining only provided evidence).
- HTTP API exposes `GET /api/changes/{id}/explanation` or enriches `GET /api/changes/{id}` with an optional `explanation` object.
- Tests cover template synthesis, LLM prompt generation, API timeouts, invalid API responses, empty evidence handling, and graceful degradation when offline.

Files expected:

- `internal/explain/explainer.go`
- `internal/explain/template.go`
- `internal/explain/llm.go`
- `internal/explain/explainer_test.go`
- `internal/config/config.go`
- `internal/httpapi/changes.go`
- `internal/httpapi/changes_test.go`
- `README.md`
- `docs/kanban/week-5.md`

Implementation notes: explanations are requested through
`GET /api/changes/{id}/explanation`; detection and scoring remain independent.
Templates operate without credentials. Optional `SENTINEL_LLM_API_KEY`,
`SENTINEL_LLM_ENDPOINT`, `SENTINEL_LLM_MODEL`, and `SENTINEL_LLM_TIMEOUT` configure
an external chat-completions provider. The server reserves request time for local
fallback. Responses attribute template versus AI output and identify provider
fallback without exposing diagnostics/secrets. Prompts contain bounded evidence
and current-baseline context, exclude review notes, and distinguish historical
findings from current state. Prompt constraints reduce unsupported assertions but
do not establish factual correctness of AI text. Basic website explanation rendering is included in W5-04 at the user's request.
The Behavioral Analysis card offers finding selection, explicit generation, AI/model
attribution, local fallback notices, and loading/error/empty states. W5-07 retains
notes editing, richer baseline comparisons, and notification settings.
Tests use local providers to verify success, malformed responses, timeouts,
offline fallback, empty evidence, read-only API behavior, and configuration.
Local mock-provider tests cover failures. The user also verified a successful
Gemini 3.5 Flash-Lite response on a saved PCAP finding.

### W5-05 task details

Description: Expand network collection adapters to support continuous streaming ingestion without manual capture stops.

Acceptance criteria:

- `collect.PacketCollector` supports reading continuously from a live stream (named pipe / FIFO, live socket, or growing capture file).
- `collect.FlowLogCollector` supports listening on a UDP port for live NetFlow v5 datagrams (`SENTINEL_NETFLOW_LISTEN_ADDR`).
- Streaming buffers observations into measurement intervals, flushing periodically to `ingest.Service` without accumulating unbounded memory.
- Graceful shutdown: draining active buffers and closing listener sockets promptly on context cancellation.
- Tests cover continuous chunk reading, UDP NetFlow listener ingestion, buffer flush cadence, and clean cancellation under load.

Files expected:

- `internal/collect/streaming_packet.go`
- `internal/collect/netflow_listener.go`
- `internal/collect/streaming_test.go`
- `internal/ingest/service.go`
- `internal/config/config.go`
- `internal/app/app.go`
- `docs/network-collection-adapter.md`
- `docs/kanban/week-5.md`

Implementation notes: implemented `StreamingBuffer` with bounded memory capacity (default 10,000 unique conversation keys), thread-safe in-place aggregation, and deterministic sorting. Implemented `StreamingPacketCollector` supporting reader streams, named pipes, FIFOs, and tailing growing files (`SENTINEL_PCAP_STREAM=true`). Implemented `NetFlowListener` listening on UDP socket (`SENTINEL_NETFLOW_LISTEN_ADDR`, e.g. `:2055`), validating NetFlow v5 headers and flow records, attributing IP endpoints, and periodically flushing batches into `ingest.Service.IngestBatch`. Clean shutdown closes listener sockets immediately to unblock `ReadFrom`, and drains active buffers via a bounded timeout context (`3s`) to guarantee no observations are lost. Comprehensive test suites verify continuous chunk processing, tailing captures, NetFlow UDP ingestion, buffer flush cadence, bounded memory under load, and graceful shutdown.

### W5-06 task details

Description: Build a network behavioral audit and summary report generator producing exportable executive summaries of network state, baseline deviations, and triage progress.

Acceptance criteria:

- Generates structured audit summaries across an operator-specified time window (`start` to `end`).
- Summary includes: monitored device count, total traffic volume, new devices seen, baseline drift metrics, distribution of detected deviations by risk/rule, and triage status breakdown (detected vs. reviewing vs. explained vs. dismissed).
- Output formats: structured JSON (for programmatic ingestion) and readable Markdown / plain text (for executive reporting or compliance records).
- Available via CLI (`cmd/sentinel-report -start ... -end ... -format markdown|json`) and HTTP API (`GET /api/reports/summary?start=...&end=...&format=...`).
- Tests cover date range filtering, empty data periods, aggregate metric accuracy, format rendering, and cancellation.

Files expected:

- `internal/report/summary.go`

### W5-09 task details

Description: Complete the growing-PCAP application path introduced by W5-05 so a Windows operator can leave dumpcap capturing while Sentinel stores and analyzes new activity.

Acceptance criteria (implemented):

- `SENTINEL_PCAP_STREAM=true` enables append-only file tailing for regular PCAP files; non-regular inputs retain stream semantics.
- Temporary EOF inside global headers, packet headers, and payloads waits for remaining bytes without losing parsing state. Cancellation also works while waiting for the first header.
- Scheduled PCAP analysis does not save already persisted flush batches again; affected baseline windows are evaluated from stored observations across flushes.
- Collector read failures can reach scheduled analysis instead of silently leaving the application idle.
- Regression tests exercise delayed appends, split writes, cancellation, cumulative volume detection, and traffic totals in both memory and SQLite.
- `docs/demo.md` includes separate Windows terminals for dumpcap, Go, and Vite. The adapter guide explains flush/analysis timing and limitations.
- `scripts/start-live-capture.ps1` automatically chooses a capture-capable active physical Wi-Fi/Ethernet adapter using default-route metrics and GUID matching. Overrides, listing, and a no-capture `-CheckOnly` option are available. New capture filenames are unique and existing files are not overwritten.
- `start.cmd` starts capture, the compiled Go backend, and Vite from one terminal, automatically supplies the capture path and database, checks service readiness before opening the website, rejects occupied ports, and stops only its owned processes on Ctrl+C. First-run frontend installation is automatic when Vite is missing. Logs/captures/binaries go in ignored `.sentinel/` run folders.
- Live mode defaults to `.sentinel/live.db`, ignores old database environment settings and demo databases, and only changes databases with an explicit `--database` argument. Baselines are explicitly trained from the normal live observation history. Runtime metadata and the dashboard distinguish streaming capture from static PCAP import.
- SQLite stores use a shared WAL initialization policy plus bounded busy waiting, allowing capture writes, baseline lookups, finding writes, and dashboard readers to coexist. Regression tests hold an active writer during baseline reads and an active reader during observation/finding commits.

Validation: full `go test -timeout 90s ./...` and `go build ./...` passed. Collection/application regression suites also passed five consecutive runs. PowerShell guide blocks parsed successfully. Growing-file tests use simulated packet writes. A launcher smoke attempt started real capture and Go using a separate ignored test database; an existing Vite prevented the new frontend from binding. The corrected preflight now rejects that IPv6 loopback port conflict before capture starts.

Additional validation: adapter-selection tests passed with synthetic metadata for routing preference, GUID matching, disconnected/virtual exclusion, IPv6, ambiguous/missing routes, and overrides. `-CheckOnly` selected Wi-Fi against the actual Windows/Npcap inventory without starting a capture.

Launcher tests cover configuration isolation, argument validation, occupied-port refusal, HTTP readiness, canceled waits, and cleanup that leaves unrelated processes running. No actual network capture is required by these tests.

After the WAL fix, a separate live smoke database completed six scheduled analysis cycles and eight successful dashboard API samples while recorded traffic increased. The launcher test was then stopped and its listeners were confirmed closed. Full backend tests and build passed again; the user's live database was not modified by that smoke test.

Scope: the operator runs `start.cmd`, which selects an adapter and invokes external dumpcap alongside Go and Vite; the capture-only script remains available for troubleshooting. This does not implement capture-file rotation/truncation, persisted restart offsets, or automatic baseline training. Fresh capture filenames are recommended: restarting on an old file rereads it and different aggregation boundaries can duplicate history. Existing W5-06 and W5-07 work remains separate.

### W5-10: Website-controlled live learning and approval

- Added durable live sessions, per-device sufficiency, candidate review, explicit
  approval, monitoring, cancellation, and relearning through the dashboard/API.
- Live capture continues throughout. Initial missing baselines stay in learning;
  old approved profiles remain active while replacements are prepared.
- Dedicated `.sentinel/live.db`; no demo import or manual timestamp entry required.
- Validation: memory/SQLite lifecycle, rejection before sufficient history,
  idempotent approval, retraining, restart, request validation and private heartbeat.
  Real Wi-Fi capture exercised learning, review, approval, monitoring, and restart
  in a separate ignored test database.

### W5-11: Coverage and comparable robust measurements

- Launcher-authenticated heartbeats record capture-process coverage; restart/gaps
  break continuity. Per-second ingestion preserves fixed measurement boundaries.
- Demo: six complete 10-second windows and three active. Standard: thirty complete
  minute windows and five active. A ten-second allowance settles pending flushes.
- Covered idle time is distinct from missing capture. Active-window median, P95,
  and MAD model bursts; the current rule uses three times active-window P95.
- Timing alerts require seven days of per-device history and six covered days.
  Short profiles remain provisional. These minimums are test gates, not a claim
  of production accuracy or representative network coverage.
- Validation covers gaps, partial buckets, idle IoT bursts, timing maturity,
  the last active bucket after traffic stops, persistence failures, and live capture.

### W5-12: Version history and exact finding provenance

- Approval saves immutable versioned profiles with training period, sample counts,
  and approval time/session. SQLite approval and active-profile replacement are atomic.
- Findings preserve the exact detection snapshot; versioned IDs distinguish retraining.
  Review annotations and SQLite reopen retain provenance. Explanations prefer this
  historical snapshot, with qualified current-profile fallback for older findings.
- Validation covers second approval/history preservation, independent snapshot copies,
  memory/SQLite review updates and reopen, detection version IDs, and legacy contracts.

### W5-13: Conservative identity and destination evidence

- Passive Ethernet/IP and DHCP evidence appears in the dashboard. Explicit identity
  links require shared unambiguous MAC evidence; cycle/unsupported/ambiguous links
  are rejected. Old observations remain intact; analysis includes approved aliases.
- Matching observed plaintext UDP DNS queries/responses provide bounded per-client,
  TTL-scoped exact domain context. Known service domain/IP changes can avoid noisy
  destination findings; unknown addresses retain the original rule behavior.
- Validation covers DHCP, matched/unmatched/expired DNS, unrelated client/port,
  malformed compression, explicit identity linking, repeated domain addresses, and
  new destinations with preserved baseline provenance.
- Limits: MAC/DHCP evidence is not authenticated identity. No TCP/encrypted DNS or
  IPv6 extension-chain DNS support, no broad domain trust, and no automatic baseline
  adaptation. Visibility depends on the capture point. Raw coverage retains thirty
  days; passive identity/DNS context is bounded. See `docs/demo.md` for the workflow.
Validation for W5-10 through W5-13: full Go regression suite and command builds, frontend lint and production build, nine launcher tests, adapter-selection checks, and live Wi-Fi learning/approval/restart smoke passed. Only the existing frontend chunk-size advisory remains. Test captures used a separate ignored database; no demo or user live database was imported or replaced.

### Withdrawn router integration

Removed the unfinished gateway-discovery/setup API, website source selection,
router startup mode, and associated setup instructions at the user's request.
The desktop launcher no longer consults old router preferences. Actual databases
and captures are retained. W5-05 standalone flow collectors are separate working code.

### W5-14: Desktop dashboard and fixture-report cleanup

Removed unfinished router setup from the product interface. Desktop capture is the
single launcher workflow. The dashboard shows recorded bytes instead of a fixture
benchmark, a compact capture-visibility summary, and meaningful inactive-source
messaging for an older standalone flow service. Baseline learning, approvals,
version history, explanations, and saved review data remain available.
W5-14 validation: complete backend regression suite, nine launcher tests, frontend lint/build, and browser verification of removed router controls passed. Existing running binaries need a normal launcher restart to use desktop capture. No databases or captures were deleted.

Removed the Fixture Evaluation & Export panel from Behavioral Analysis and removed
automatic evaluation requests and unused frontend evaluation types. Controlled
evaluation remains available through the backend diagnostic API and evaluation
commands for developer regression checks. It is not a per-device report or a live
accuracy measurement. Live FP/FN scoring requires independently labeled outcomes.
Updated the demo guide and API contract to explain this separation. Browser
verification confirmed the device analysis page ends with protocol evidence and
explanation controls, without fixture scores. Frontend lint and production build passed.

### W5-15: Device navigation and observed network identity

Baseline card names, approved-history names, and identity-context names open the
matching device detail page using the stable device ID. Existing captured MAC
evidence is now returned by the inventory API and displayed in inventory, details,
and baseline cards. Multiple MACs remain visible as evidence; no definitive MAC
is chosen when the observed addresses conflict.

The live collector extracts DHCP option 12 hostnames and mDNS/LLMNR host-address
answers matching the sender IP. It does not turn website DNS queries or service
instance labels into device names. Names and source labels persist with the
existing learning identity state in SQLite; metadata is also available in memory.
Devices without captured announcements retain their IP name. Network-advertised
names are not authenticated identity, and existing capture visibility limits remain.

Validation: full Go regression suite passed with local test networking enabled;
frontend lint/build passed. Tests cover hostname extraction, truncated/malformed
packets, unrelated-address rejection, metadata persistence, ambiguous MACs, and API
fallback. Browser verification confirmed a baseline-card click opens its matching
device page. Restart the launcher to load the updated backend; no database reset
or retraining is required.

### W5-16: Multi-source local identification

The live service checks observed on-link devices automatically with four concurrent
workers, bounded timeouts and five-minute retry spacing. It combines passive names
and MACs with host neighbor records, local/reverse DNS, mDNS reverse-PTR, UPnP
friendly names and seven selected TCP service checks. The offline IEEE MA-L snapshot
contains 40,347 prefixes. Randomized/private addresses are identified as such;
ambiguous MAC histories do not receive a definitive manufacturer attribution.
Manual device labels override discovered names, persist in SQLite, and can be removed.
Device IDs and baseline/history references stay unchanged. Service profiles are
qualified hints; silent devices may still lack names. This is not an exhaustive
OS/model fingerprint database or a guarantee of whole-network visibility.

Validation: registry/scope/neighbor/parser tests, bounded-description URL checks,
manual-label persistence/restart and API regressions passed. Full Go suite and
build passed. Discovery shutdown waits for owned workers before closing stores.
No user's labels, baselines or captured history were replaced during testing.

### W5-17: Browser view restoration

Added resilient browser-local choice storage, independent per-page filters and
searches, selected device/finding retention, persistent expanded details and query
forms, and same-tab page/region scroll restoration after asynchronous panels mount.
Generated explanations can be redisplayed without calling the provider again.
Loading flags and in-flight actions are not restored. Browser storage removal resets
view preferences; server records remain intact. The preview map/settings preserve
choices separately from live workflow data.

Validation: frontend lint and production build passed. Browser reload retained the
latest-activity dashboard window and restored the Devices page with its search,
sorting and expanded filter panel. Returning to Dashboard retained its independent
window. Existing frontend bundle-size advisory remains.

### W5-18: Built-in subnet discovery

Native ICMP/Windows SendARP subnet sweeps create separate discovery inventory,
with bounded native HTTP/SSH/UPnP evidence and scope/phase diagnostics. The launcher
confines normal discovery to the selected capture interface. The previously added
external scanner adapter and its installation requirement were removed under W5-19.
A live native sweep found nine responding hosts; no synthetic traffic was saved.

### W5-19: Native device categories and advertised models

Removed the external scanner process, path/environment lookup, XML adapter, related
UI warnings and installation instructions. Added metadata-only IPP printer queries,
correlated DNS-SD model/service advertisements, local hardware/chassis identification,
and evidence-based categories. Model/category/confidence appear in device inventory
and details, with Laptop/IoT filters using the classification groups. NIC vendor is
separate from product manufacturer. Hostname-only inferences are labeled and do not
invent model names. Existing user records, labels and baselines remain intact.

Live read-only identification returned HP ENVY Photo 6200 series for the printer
and ASUS ROG Zephyrus G14 GA402RJ for the local laptop. The Android device exposed
only its generic hostname and remains Android device without an invented model.
These checks wrote no database records. Protocol regression checks cover truncated
or unrelated DNS-SD/IPP responses, metadata-only printer operations, category
precedence and rejection of manufacturer/port-only overclassification.
Full Go tests/build and frontend lint/build passed. An isolated website check
displayed the actual printer/laptop models and Android category from read-only
queries. Missing MAC evidence now displays safely without crashing learning UI.

### W5-20: Address identity audit and provenance

Inventory groups probable IPv4/IPv6 pairs only when they share one endpoint MAC
after excluding broadly shared bridge/proxy evidence. Matching names alone never
merge devices. Multiple IPv4 addresses with one MAC remain review candidates.
The grouping checkbox persists and exposes individual addresses on demand. It
does not rewrite observations, baselines, findings, or manual identity links.
Unspecified addresses are omitted from device inventory presentation; IPv6
addresses display directly. Shared MACs and name sources are visible. Existing
classification rules infer categories, while exact models must come from device
advertisements or local operating-system hardware metadata. Partial probes retain
previously obtained native model/category evidence.

Validation: focused Go API/discovery/learning tests, frontend lint/build, and
Node inventory grouping tests passed. A read-only snapshot website check grouped
49 address records into 28 probable-device rows, including one ASUS row with its
IPv6 history accessible. No live records were deleted, merged or relabeled.

### W5-06: Behavioral audit and summary report generator

Added the read-only summary API and report-summary CLI, with Markdown/JSON output,
paired historical timestamps and a last-24-hours default. Reports cover observed
inventory and traffic, comparable current-baseline drift, finding risk/status,
annotations and current closure metrics. Historical-state and capture limitations
are explicit. No detection, baseline training or AI requests occur on export.
CLI output uses the active backend and refuses to overwrite an existing file.
Memory/SQLite integration tests cover half-open periods, post-period review state,
missing baselines, saved detection context and empty reports. Other tests cover
partial measurement buckets, failed reads/cancellation, Markdown escaping, CLI
API export, malformed arguments, and failure without creating an export.

Validation completed: full Go regression suite, backend/report CLI builds, CLI help smoke check, and whitespace checks passed.

### W5-21: Count semantics and confirmed active-network reset

Corrected dashboard labels/denominators and exposed probable grouped inventory
counts beside address totals. Added a local-only, JSON/header/typed-confirmation
reset endpoint and Settings control. SQLite deletion is atomic and validates that
all stores use the same physical database. Reset clears network observations,
imports, baselines/versions, findings/reviews/notes, identities and learning context;
it retains configuration and external captures/logs/exports. A durable next-second
boundary rejects pre-reset buffered packets and metadata without rereading the
capture file. Discovery probe cache and analysis/notification state refresh.
Tests cover memory/SQLite reset, persistence, stale batches/metadata, raw packet
cutover, cancellation, SQLite rollback and local/origin/confirmation protections.

Validation: full Go suite, backend build, frontend lint/build passed. The reset confirmation UI was checked against temporary empty memory stores: disabled before the phrase, enabled after the exact phrase, and canceled without deletion. The live user database was not reset.

### W5-22: DHCP identity history repair

Fixed laptop MACs being classified as proxies merely because they appeared under
multiple historical/privacy addresses. Current OS interface assignments now take
precedence; old local-host profiles can be grouped with matching interface MAC
evidence while unrelated historical MACs remain separate. The primary row uses
the current IPv4 address. History warnings explicitly identify the source address,
and reused-IP traffic totals remain qualified rather than erased. Added unknown
classification reasons and pending-probe explanations. No database reset is needed.
Tests cover the reported local IPv4 change plus IPv6 case, unrelated MAC history,
many IPv6 addresses, generic ambiguous matches and frontend current-row selection.

Validation: full Go regression suite and backend build passed, targeted grouping tests passed after the final adjustments, and frontend lint/build passed. A separate read-only inventory snapshot displayed one ASUS group at the OS-current IPv4 with its previous IPv4/IPv6 addresses and historical MAC evidence. No live records were deleted or reset.

### W5-23: Device categories and measured presence

Replaced the laptop/IoT/anomalous tabs with persistent category and device-type
selectors plus an independent open-findings filter. Phones, tablets and Android
hosts no longer default to IoT. Computers, network equipment, printers/scanners,
media/entertainment and storage/servers have separate groups. IoT retains
smart-home accessories, cameras and advertised lights/outlets/sensors/thermostats,
with HomeKit category hints qualified as advertised roles, not verified products.
UPnP device descriptions retain advertised roles. Unsupported evidence stays
unknown; interface vendors and open ports alone never establish an exact product.

Presence now uses live captured **source** packets and positive discovery replies,
expiring after six minutes to accommodate the five-minute discovery cadence.
Current OS-assigned interfaces are online. Historical/imported byte totals, cached
names, destination packets and ARP-cache associations do not prove presence.
Two recent unsuccessful checks produce **Not responding**, with an explicit
sleep/firewall caveat; stale positive evidence produces **Not recently seen** and
no evidence produces **Unverified**. Silence is never called proven power-off.
The API exposes reasons and last source/reply/check times; grouped rows use a
recently online member while preserving address histories. Live presence metadata
persists across restarts and respects network reset cutoffs.

Validation: Go regression suite, backend build, frontend lint/build, inventory
helper tests and separate browser UI checks. No live database reset or capture
restart was performed during verification.

### W5-24: Responsive investigation pages

Standardized the UI on **Open findings**, keeping API field names compatible.
Alerts now renders a compact newest-first table with 25 rows, four risk counts,
independent filters and persisted paging. Filter changes do not repeat the finding
request. Only selecting a finding downloads full evidence; the review shows up to
25 attached rows with an explicit export for the full attachment set. No findings
or observations are removed. Critical risk no longer asserts an active breach.

Added `GET /api/changes?view=summary`. Memory/SQLite stores supply metadata without
copying/decoding raw evidence, notes or detection baselines. The default list and
single-finding endpoints retain full details. Inventory/overview counts also use
metadata. Initial app requests publish independently as they arrive.

Added `GET /api/observations/summary?deviceId=...&start=...&end=...`. SQL aggregates
protocol counts/bytes/connections, destination counts and the top 50 destinations
inside a consistent read transaction over [start,end). The memory fallback produces
matching totals/order. Behavioral Analysis uses this summary rather than fetching
all seven-day observations. Its explanation selector shows 50 searchable options
at a time, and baseline address lists expand inside a bounded area. Raw historical
observation queries and exports remain available.

The network view uses probable grouped inventory and hides unspecified addresses.
Selected-device details keep group history metrics separate from address-specific
activity. Destination rows are paged eight at a time within a bounded panel, with
search over the top 50 and an explicit coverage/period disclosure.

Validation includes memory/SQLite parity, window boundaries, ranking limits,
summary/full-detail compatibility, canceled reads, invalid parameters, full Go
regression, frontend checks and browser checks against a read-only real database.
A local sample with approximately 7,390 findings measured the full finding list at
635 ms / 17,255,705 bytes versus 89 ms / 2,840,233 bytes for summaries. One address's
observation response was 7,507,141 bytes versus 4,976 bytes for its summary. These
are local samples, not a general performance guarantee. Browser checks verified
bounded rows, saved pagination, on-demand review, network paging and analysis.

### W5-25: LAN identity scope and Internet peer separation

The real database audit found 51 observation device IDs with zero global Internet
addresses, alongside 816 public destination addresses out of 894 recorded
destinations at the time of inspection. Destinations are contacted peers, not
additional LAN devices. The network detail panel now makes that distinction
explicit. These counts are a point-in-time audit, not permanent inventory values.

Removed the PCAP attribution fallback that treated an unrecognized external source
as a device when neither endpoint was local. Live desktop capture now configures
a strict mapper from the launcher-selected interface's active prefixes. With no
prefixes, strict collection fails closed rather than accepting every private
network. It rejects unspecified, multicast, IPv4 network/broadcast, loopback and
off-LAN host identities while preserving inbound/outbound Internet peers in
local-device evidence. Metadata follows the same LAN boundary. Local IPv6 is
identified by the on-link prefix, including globally routable addresses actually
assigned to the LAN; private ranges on unrelated networks are not automatically
local.

Live HTTP inventory, finding lists and overview counts use the same scope.
Explicit historical observation/finding detail queries and audit history remain
available; no stored records are deleted or rewritten. File/demo imports do not
inherit the current desktop's subnet scope, although public-only PCAP transit
records no longer invent a local device.

Validation covers external-to-external traffic, both Internet directions with a
local endpoint, off-subnet private hosts, IPv4 broadcasts, IPv6 LAN membership,
empty scope, metadata exclusion, consistent inventory/overview counts and retained
legacy records. Full regression and frontend checks passed with W5-24.

### W5-26: Capture heartbeat and learning request contention

A persisted session was still learning across several hours of recorded traffic.
Status and review calculated historical profiles while holding the same mutex
used by launcher heartbeats, packet metadata and device identity reads. Each
profile also repeated the full inventory aggregation and linearly searched every
DNS binding for each observation. Slow status requests could therefore interrupt
verified coverage and make the inventory time out.

Status and review now take an independent state snapshot, release the metadata
lock before historical queries, and revalidate the session/reset boundary before
returning or publishing candidates. Review preserves heartbeats and metadata that
arrive during its calculation. Training reuses one inventory read for all profiles
and indexes DNS by canonical client and destination, preserving timestamps, TTLs
and alias rules. Cancelled requests stop bucket processing. Heartbeat authentication,
coverage gap rules, eligibility thresholds and saved data remain unchanged.

Regression tests pause historical reads while checking heartbeat, source metadata,
inventory access and cancellation. Tests also verify no per-device inventory
rescans and identical indexed DNS results across clients, aliases, expiry and
overlapping bindings. The full Go suite passed. Concurrent read-only checks of
the real database measured inventory at 179 ms and learning status at 335 ms;
these are local samples, not guaranteed response times.

### W5-27: Network reset through the website proxy

The website sends Origin `http://localhost:5173`, while Vite forwards its API
request with Host `localhost:8080`. The reset endpoint incorrectly required these
to match even though this is the normal launcher setup. It now also accepts exact,
explicitly configured loopback website origins. Remote configured CORS origins,
unconfigured local ports, malformed origins and forwarded-host claims do not gain
reset access. Local connection/Host checks, JSON, the custom reset header and
typed confirmation remain required. Regression checks cover the proxy Host/Origin
combination, IPv4/IPv6 loopback origins and rejected origins using a fake reset
callback; verification does not clear the user's database.

### W5-28: Local-device baseline training

Live learning now displays one card per probable inventory device, using the
same address grouping and device name as the Devices page. IPv4/IPv6 profiles
are nested within that card, with explicit readiness and approval for each
address. Partial approval stays visible: approving IPv4 never silently approves
IPv6. Cards link to the inventory device. Discovered devices without captured
traffic show a waiting state; addresses outside a frozen session require renewed
learning. Session counts are distinct from previously saved baseline history.

The live learning service receives the capture interface's LAN prefixes before
startup. Candidate construction, untrained-address status, visible saved
candidates/history, metadata and approval exclude off-LAN identities. Public
destinations remain legitimate communication evidence. Empty scope fails closed;
existing history remains stored. File-based/offline training retains its dataset
scope. Tests cover local IPv4 and IPv6, external/off-subnet sources, unspecified
and broadcast addresses, old external candidates, empty LAN scope, grouping,
partial approval and identity aliases. Full Go tests, frontend lint/build and
inventory/grouping checks passed. Browser verification showed the Android device
with its IPv4 and IPv6 profiles under one named card.

### W5-29: Evidence-based address grouping across networks

A second network's screenshot showed IPv4 records with endpoint and forwarding
MAC associations, and separate IPv6 records whose modified EUI-64 identifiers
matched the endpoint MAC. The previous rule rejected every record with multiple
MACs, even where this additional address evidence supported a probable pair.

Grouping now checks the standard modified EUI-64 transformation (RFC 4291,
Appendix A) against an actually observed MAC. An IPv4 record can join that group
only when exactly one corroborated endpoint MAC is associated with it and that
MAC occurs at only one IPv4 address in the inventory. Reused IPv4 MACs and multiple
possible endpoints remain separate. Random/privacy IPv6 addresses do not acquire
an invented MAC. Existing local-OS and unambiguous matching-MAC grouping still
apply. Captured frame MACs, observations, baselines and finding histories remain
stored separately. This groups probable interfaces, not guaranteed physical boxes.

Grouped rows prefer an observed hostname from another member when the primary
IPv4 name is only its IP fallback. Names do not establish group membership.
No customer subnet, MAC, gateway address or device name appears in the algorithm.
Regression fixtures generate 60 different address/MAC layouts across three IPv4
ranges and link-local, ULA and global IPv6 prefixes, including mixed forwarding
MACs. Negative cases cover shared IPv4 associations, absent observed-MAC proof,
invalid interface identifiers and identical names on unrelated devices.

Validation: full Go regression tests and backend build passed; frontend grouping
tests cover name selection, separate-device preservation and baseline grouping.
The affected remote network's database was not accessed or modified.

### W5-30: Ranked evidence and a reusable device fingerprint library

Replaced first-match classification with independent ranked candidates. Local
hardware identity and explicit device roles outrank name hints; generic media
services cannot hide a more specific reported model. Advertisement order does
not affect classification. Conflicting strong roles remain in the evidence.

The embedded JSON fingerprint library describes product-family hostname patterns
and advertised model/service text for consoles, TVs, streaming devices, speakers,
storage, networking, cameras, printing and smart-home roles. These reusable rules
do not contain customer IPs, MACs or personal names. Rules classify categories;
they never synthesize an exact model. Generic names, opaque models, bare port
numbers and NIC vendors remain insufficient. The library is extendable through
reviewed rules and positive/negative tests; it is not a crowdsourced database or
a guarantee that every device can be recognized.

Added scanner and printer-data-stream DNS-SD queries with existing endpoint
association checks; printing plus scanning roles yield Multifunction printer.
UPnP friendly names are retained independently of existing mDNS/reverse-DNS names,
and partial probes retain previously reported roles. New model/name hints report
their source and inference confidence, keeping stored observations and baselines
unchanged. Regression checks cover different product families and anonymous model
examples, misleading names, vendor/port-only negatives, strong-role precedence,
model versus generic media service, advertisement permutation and scanner binding.

Validation: full Go regression suite and backend build passed. Read-only checks
of existing identity metadata classified `lgwebostv.local` as Television and
`XBOX` as Game console with hostname-inference confidence, while `pvs.local`
remained Unknown. These are validation examples, not customer-specific registry
entries. New probes can add evidence; classification does not require a reset.
