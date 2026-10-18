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
| W5-05 | Medium | Implement continuous streaming collection pipeline | Collection adapters support continuous streaming input (such as FIFO named pipes, tailing captures, or live NetFlow UDP listener daemon) allowing continuous ingestion without manual capture stops. |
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

- `core.BehavioralChange` domain model includes optional analyst notes, operator identifier, and notes update timestamp (`Notes`, `ReviewedBy`, `NotesUpdatedAt`).
- SQLite change store schema is updated with backward-compatible migrations or columns to persist notes durably across process restarts.
- `PATCH /api/changes/{id}` supports updating notes independently or alongside status transitions (`status`, `notes`, `reviewedBy`).
- `GET /api/changes/{id}` and `GET /api/changes` return notes fields in camelCase JSON.
- Concurrency-safe updates: note updates preserve existing status and evidence; concurrent status and note edits merge or update atomically without data corruption.
- Tests cover SQLite persistence, restart survivability, empty notes, maximum length validation, concurrent updates, and API contract compliance.

Files expected:

- `internal/core/change.go`
- `internal/core/change_store.go`
- `internal/store/sqlite_change.go`
- `internal/store/change_memory.go`
- `internal/store/sqlite_change_test.go`
- `internal/store/change_memory_test.go`
- `internal/httpapi/changes.go`
- `internal/httpapi/triage.go`
- `internal/httpapi/triage_test.go`
- `docs/frontend-api-contracts.md`
- `docs/kanban/week-5.md`

Implementation notes: `PATCH /api/changes/{id}` accepts optional `status`, `notes`,
 and `reviewedBy`; at least one is required. GET list/detail return `notes`,
 `reviewedBy`, and nullable UTC `notesUpdatedAt`. Empty strings clear annotations;
 nulls are rejected. Limits: 4000 Unicode characters for notes, 200 for reviewer;
 request limit 32768 bytes. Updates preserve omitted fields and evidence, and
 detection replay preserves notes even while status is still detected. SQLite
 updates use one atomic UPDATE RETURNING statement across independent connections.
 Existing databases gain annotation columns automatically. Reviewer identity is
 self-reported. The website editor remains W5-07. Tests cover legacy migration,
 SQLite reopen, concurrent edits, validation, idempotency, replay, and API fields.

### W5-03 task details

Description: Add an operational alert dispatcher that sends event-driven notifications (such as HTTP webhooks or alert logs) when scheduled analysis detects high-risk or critical changes.

Acceptance criteria:

- Configurable notification sinks: stdout structured alert log and HTTP webhook POST (e.g., Slack, Discord, or generic JSON webhook target via `SENTINEL_ALERT_WEBHOOK_URL`).
- Alert filtering: configurable minimum risk threshold (`SENTINEL_ALERT_MIN_RISK=medium|high|critical`, defaulting to `high`).
- Alert deduplication and cooldown: identical findings on repeated scheduled cycles do not spam notifications unless status reopens or severity escalates.
- Non-blocking execution: webhook dispatch occurs asynchronously or with strict HTTP timeouts (`SENTINEL_ALERT_TIMEOUT`) so downstream network delays never block the detection loop.
- Payload contract: standardized JSON payload containing alert timestamp, device ID, risk severity, rule summary, and key evidence items.
- Tests cover webhook payload formatting, threshold filtering, deduplication cooldown, dispatch failure resilience, and context cancellation.

Files expected:

- `internal/alert/dispatcher.go`
- `internal/alert/webhook.go`
- `internal/alert/dispatcher_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/app/app.go`
- `internal/app/app_alert_test.go`
- `README.md`
- `docs/kanban/week-5.md`

Implementation notes: Delivered `internal/alert` package featuring `Dispatcher`,
 `LogSink`, and `WebhookSink`. Added runtime configuration fields `AlertWebhookURL`,
 `AlertMinRisk`, `AlertTimeout`, and `AlertCooldown` with full validation. Payloads
 feature standard finding fields (`timestamp`, `deviceId`, `risk`, `severity`,
 `summary`, `changeId`, `status`, `evidence`) and chat compatibility (`text` for Slack,
 `content` for Discord). Deduplication maintains thread-safe state keyed by finding ID,
 suppressing duplicate dispatches within cooldown unless severity escalates or status
 transitions back to detected/reviewing. Scheduled analysis in `internal/app` dispatches
 alerts without interrupting detection loops if sinks encounter errors.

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
- `internal/config/config.go`
- `internal/app/app.go`
- `docs/network-collection-adapter.md`
- `docs/kanban/week-5.md`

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
- `internal/report/summary_test.go`
- `cmd/sentinel-report/main.go`
- `cmd/sentinel-report/main_test.go`
- `internal/httpapi/reports.go`
- `internal/httpapi/reports_test.go`
- `docs/kanban/week-5.md`

### W5-07 task details

Description: Enhance frontend dashboard review workflows with investigation notes editing, baseline-vs-observed comparative diff visualization, and AI explanation display.

Acceptance criteria:

- Change detail view allows operators to view, add, and update investigation notes and reviewer identity.
- Evidence comparison view clearly visualizes baseline expectations versus observed metrics (e.g. expected volume range vs. observed spike, normal UTC hours vs. anomalous activity).
- Reuse the per-finding explanation card delivered in W5-04 where needed in triage; preserve AI-generated versus template-generated attribution.
- Webhook/alert configuration status is visible in Service Settings.
- Responsive layout maintains usability across desktop and mobile screens.
- Frontend lint and production build pass cleanly.

Files expected:

- `frontend/src/ChangeDetailModal.tsx` (or updated `LiveDashboard.tsx` / `pages.tsx`)\n- `frontend/src/EvidenceComparison.tsx`\n- `frontend/src/ExplanationCard.tsx`\n- `frontend/src/ServiceSettings.tsx`\n- `docs/kanban/week-5.md`

### W5-08 task details

Description: Draft the Week 6 implementation plan focused on production deployment packaging, access control boundaries, capture performance benchmarks, and release readiness.

Acceptance criteria:

- Week 6 has a dedicated Kanban document at `docs/kanban/week-6.md`.
- The plan defines clear operational hardening goals: container packaging (Docker/compose), optional API authentication (API keys/tokens), high-volume capture performance benchmarking, and production release criteria.
- Tasks define concrete outcomes, acceptance criteria, and expected files.
- Dependencies and sequencing constraints are documented.

Files expected:

- `docs/kanban/week-5.md`
- `docs/kanban/week-6.md`

---

## Week 5 Acceptance Criteria

- Multi-day evaluation experiment reproduces Phase 1–3 scenarios and quantitatively compares raw monitoring versus behavioral baseline analysis.
- Analyst investigation notes are persisted durably in SQLite and accessible through HTTP APIs.
- Operational alerts are dispatched via webhooks when high-risk changes occur, with verified deduplication.
- Optional AI explanation service generates human-readable evidence summaries with deterministic local template fallback.
- Continuous streaming collection can ingest live PCAP streams and NetFlow UDP datagrams without manual restarts.
- Executive behavioral audit summaries are exportable via CLI and HTTP API.
- Frontend review UI supports notes, baseline diffs, and explanations.
- All Go tests pass (`go test -count=1 ./internal/... ./cmd/...`), Go binaries build (`go build ./cmd/...`), and frontend checks pass (`npm run lint`, `npm run build`).
