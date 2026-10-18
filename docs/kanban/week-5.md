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
| W5-06 | Medium | Build network behavioral audit and summary report generator | A CLI command and API endpoint (`GET /api/reports/summary`) generate executive behavioral audit reports (Markdown/JSON) across configurable historical periods, detailing active inventory, baseline drift, detected deviations, and resolution metrics. |
| W5-07 | Medium | Enhance frontend triage UX with notes, baseline comparison, and explanations | The dashboard review experience provides an inline notes editor, baseline-vs-observed metric comparisons, reuse of the W5-04 explanation card in review workflows, and visual notification status indicators. |
| W5-08 | Low | Draft Week 6 Implementation Plan | `docs/kanban/week-6.md` defines the next milestone: production packaging (containerization/systemd), access control/authentication boundaries, high-throughput capture benchmarking, and final release readiness. |

## Ready

None

## In Progress

None

## Done

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W5-01 | Highest | Implement multi-day evaluation suite and comparative experiment | Delivered automated multi-day simulation suite, baseline drift tolerance, scaling benchmark across 1/7/14/30-day horizons, and comparative experiment contrasting raw monitoring against behavioral analysis with CLI (`cmd/evaluate-benchmark`) and JSON artifacts. |
| W5-02 | High | Add analyst investigation notes and review annotations | Implemented atomic partial status/notes/reviewer updates, camelCase API fields, backward-compatible SQLite annotation migration and persistence, replay preservation, and memory/SQLite/API regression coverage. |
| W5-03 | High | Implement operational alerting and webhook notification dispatcher | Implemented thread-safe operational alert dispatcher supporting stdout structured JSON logs and outbound HTTP webhooks, minimum risk filtering (`SENTINEL_ALERT_MIN_RISK`), deduplication cooldown (`SENTINEL_ALERT_COOLDOWN`), escalation bypass, status reopening bypass, and non-blocking timeout resilience (`SENTINEL_ALERT_TIMEOUT`). |
| W5-04 | Medium | Add optional AI natural language explanation service | Implemented per-finding explanation API, deterministic evidence templates, optional configured chat-completions adapter with bounded prompts and deadlines, labeled local fallback, connected Behavioral Analysis explanation card, and provider/API/configuration regression tests. |
| W5-05 | Medium | Implement continuous streaming collection pipeline | Delivered continuous streaming packet collection (named pipes/FIFOs, live readers, file tailing) and live NetFlow v5 UDP listener daemon with bounded in-memory aggregation buffers, cadence flushes, and graceful cancellation draining. |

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
