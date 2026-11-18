# Week 9 - Project Polishing, Technical Debt Retirement, and System Refinement

## Overview

Week 9 is dedicated entirely to holistic project polishing, technical debt retirement,
and user/operator experience refinement across all of Project Sentinel.

While Weeks 1 through 7 established core behavioral detection, persistence, alerting,
explainability, container packaging, and operational diagnostics, and Week 8 delivered the
release candidate with test automation and defense demo seeder, Week 9 ensures that the
entire system is cohesive, robust, performant, and delightfully crafted.

This milestone targets seven core dimensions of system excellence:
1. **Frontend Bundle & Render Optimization**: Eliminating bundle size advisories via lazy
   loading and code-splitting, preventing layout shifts, and polishing loading transitions.
2. **Backend Concurrency & Database Index Tuning**: Optimizing SQLite query execution plans,
   statement caching, and reducing collector memory residency during idle lulls.
3. **Edge Case Resilience & Defensive Recovery**: Hardening packet collectors against network
   interface drops, sleep/wake cycles, corrupted PCAP headers, and disk-full edge conditions.
4. **UI Copy Harmonization & Deep Accessibility**: Standardizing terminology across screens,
   adding contextual technical tooltips, and completing full WCAG 2.1 AA keyboard/screen-reader audits.
5. **CLI Ergonomics & Terminal Formatting**: Unifying command-line flags, structured color output,
   and descriptive error diagnostics across all five CLI utilities.
6. **Codebase Hygiene & Documentation Matrix**: Eliminating dead code, consolidating duplicate
   utilities, and authoring an exhaustive operational troubleshooting guide.
7. **Email Notification Delivery**: Configurable immediate alerts, grouped finding digests,
   and scheduled audit emails with rate limits and persisted delivery outcomes.

### Milestone Scope & Boundaries

- **Focus**: Bundle optimization and code splitting, SQLite index and query tuning, interface
  disconnect/reconnect resilience, defensive packet parser recovery, UI copy and terminology
  standardization, keyboard navigation and screen-reader ARIA polish, CLI output ergonomics,
  dead code retirement, an operational troubleshooting matrix, and usable email delivery
  extending the existing notification and audit workflows.
- **Out of Scope for Week 9**: Adding major new exploratory features (such as active packet
  blocking, raw payload decryption, or complex multi-tenant cloud orchestration). Sentinel's
  scope is intentionally locked to ensure thorough hardening, elegance, and reliability of
  existing capabilities.

## Prioritization Rationale

- **Highest — W9-01 (Frontend Bundle Optimization, Code-Splitting, & Asset Polishing) & W9-02 (Backend Concurrency, Database Index Tuning, & Resource Footprint):**
  - **W9-01:** Directly resolves the persistent Vite bundle size advisory (>500 kB chunk warning)
    noted throughout development. Implements dynamic code-splitting (`React.lazy` and `Suspense`)
    for heavy panels (`DiagnosticsPanel`, `Settings`, `BaselineCandidate`, and `AuditReport`),
    optimizes vendor dependencies, and adds skeleton loaders to eliminate Cumulative Layout Shift (CLS).
  - **W9-02:** Maximizes backend responsiveness and efficiency. Profiles and optimizes SQLite
    query plans with composite indexes for large observation aggregations and finding filters;
    implements prepared statement caching, and optimizes collector memory footprint during idle capture.
- **High — W9-03 (Edge Case Resilience, Interface Reconnection, & Failure Recovery) & W9-04 (UI Copy Harmonization, Micro-Interactions, & Deep Accessibility Audit):**
  - **W9-03:** Guarantees production robustness. Hardens live packet collection against OS sleep/wake
    cycles, Wi-Fi disconnect/reconnect events, truncated/corrupted PCAP frames, and disk-full
    storage conditions with graceful operator notifications rather than crashes.
  - **W9-04:** Elevates the user experience. Standardizes terminology throughout the application
    (e.g., consistent use of "Open findings", "Discovered inventory", "Baseline profiles"), adds
    helpful technical tooltips explaining network protocols and category assignments, and executes
    a comprehensive WCAG 2.1 AA accessibility pass ensuring complete keyboard focus trapping and ARIA support.
- **High — W9-08 (Configurable Email Alerts, Grouped Digests, and Scheduled Audit Delivery):**
  - Turns existing notification delivery into readable messages for users. Severity thresholds,
    cooldowns, rate limits and grouped digests prevent one email per routine finding. Scheduled
    audit emails reuse the existing report generator and remain separately configurable.
- **Medium — W9-05 (CLI Suite Ergonomics, Terminal Formatting, & Operator Diagnostics) & W9-06 (Codebase Hygiene, Dead Code Retirement, & Static Analysis Hardening):**
  - **W9-05:** Polishes the developer and sysadmin experience across all five CLI tools (`sentinel`,
    `sentinel-prune`, `report-summary`, `benchmark-stream`, `evaluate-benchmark`), standardizing
    flag conventions, ANSI color output, progress bars for long batch runs, and standardized exit codes.
  - **W9-06:** Pays down accumulated technical debt. Retires obsolete helper functions, consolidates
    duplicated network parsing utilities, eliminates unused CSS classes and npm packages, and enforces
    strict static analysis checks with zero linter warnings.
- **Low — W9-07 (Operational Troubleshooting Matrix, Packaging Verification, & Final Polish):**
  - Consolidates an exhaustive operational troubleshooting guide (`docs/troubleshooting.md`) covering
    Npcap permissions, Docker host networking quirks, port collisions, and database locks, ensuring
    turnkey operational success.

## Backlog

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W9-01 | Highest | Frontend Bundle Optimization, Code-Splitting, & Asset Polishing | Code-splitting with `React.lazy` for heavy views, eliminating Vite chunk warnings; vendor bundle tree-shaking; smooth skeleton loaders preventing layout shifts. |
| W9-03 | High | Edge Case Resilience, Interface Reconnection, & Failure Recovery | Automatic recovery from network interface drops and sleep/wake cycles; defensive parsing of corrupted/truncated PCAP frames; graceful handling of disk-full storage. |
| W9-04 | High | UI Copy Harmonization, Micro-Interactions, & Deep Accessibility Audit | Consistent terminology across all views; contextual protocol/evidence tooltips; complete WCAG 2.1 AA keyboard navigation, focus management, and screen-reader audit. |
| W9-05 | Medium | CLI Suite Ergonomics, Terminal Formatting, & Operator Diagnostics | Standardized flag conventions, formatted ANSI color output, batch progress bars, and uniform exit codes across all 5 CLI executables. |
| W9-06 | Medium | Codebase Hygiene, Dead Code Retirement, & Static Analysis Hardening | Removal of deprecated utilities and unused CSS classes; consolidation of shared address helpers; strict zero-warning linter enforcement across Go and TypeScript. |
| W9-07 | Low | Operational Troubleshooting Matrix, Packaging Verification, & Final Polish | Exhaustive troubleshooting guide (`docs/troubleshooting.md`) for interface permissions, container networking, and database locks; final idempotent launcher verification. |
| W9-08 | High | Configurable Email Alerts, Grouped Digests, and Scheduled Audit Delivery | Website-configured SMTP sender, recipients and manager Reply-To; severity-filtered alerts and daily/weekly finding digests; send-now and scheduled HTML audit emails to IT; manual replies through the recipient's email client; durable queues, rate limits, retries and channel-specific outcomes; controlled mailbox verification. |

## Ready

None

## In Progress

None

## Done

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W9-02 | Highest | Backend Concurrency, Database Index Tuning, & Resource Footprint | SQLite composite indexes and query optimization for high-volume observation aggregation; prepared statement caching; collector idle memory footprint reduction. |

---

### W9-01 task details

Description: Optimize the frontend build and rendering pipeline through code-splitting, lazy loading, vendor tree-shaking, and skeleton loading states, resolving bundle size advisories and eliminating layout shifts.

Acceptance criteria:
- Code-splitting with `React.lazy` and `Suspense`:
  - Heavy, non-critical panels (`DiagnosticsPanel`, `ServiceSettings`, `BaselineComparison`, `ExplanationCard`, and HTML report export preview) are dynamically imported on demand.
  - Production build chunk sizes are kept strictly under 400 kB per chunk, completely resolving the Vite chunk size advisory during `npm run build`.
- Asset and dependency optimization:
  - Tree-shake unused icons and chart components, verifying that only referenced glyphs and visualization modules are bundled into vendor assets.
  - Purge unused CSS rules across `frontend/src/*.css` and eliminate duplicate style definitions.
- Loading experience and Cumulative Layout Shift (CLS) elimination:
  - Replace jarring layout shifts during data fetches with lightweight, responsive skeleton placeholders matching table rows, summary metric cards, and badge shapes.
  - Implement smooth CSS transitions for accordion expansions and modal openings without animation lag or jank.
- Production build and test verification:
  - `npm run build` completes with zero chunk size warnings.
  - All existing Vitest component and workflow tests (`npm test`) pass cleanly with lazy-loaded components wrapped in appropriate test harnesses.

Files expected:
- `frontend/src/App.tsx`
- `frontend/src/pages.tsx`
- `frontend/src/DiagnosticsPanel.tsx`
- `frontend/src/Settings.tsx`
- `frontend/src/components/SkeletonLoader.tsx`
- `frontend/src/components/SkeletonLoader.css`
- `frontend/vite.config.ts`
- `docs/kanban/week-9.md`

---

### W9-02 task details

Description: Tune backend concurrency, optimize SQLite query execution plans, implement statement caching, and minimize collector memory overhead during idle periods.

Acceptance criteria:
- [x] SQLite query optimization and composite indexes:
  - [x] Run `EXPLAIN QUERY PLAN` on hot query paths: observation aggregation by device/window, finding queries by risk and review status, and historical baseline lookup.
  - [x] Add targeted database schema indexes:
    - `CREATE INDEX IF NOT EXISTS idx_obs_device_time ON observations(device_id, observed_at_unix_nano);`
    - `CREATE INDEX IF NOT EXISTS idx_obs_device_time_proto ON observations(device_id, observed_at_unix_nano, protocol, bytes, connections);`
    - `CREATE INDEX IF NOT EXISTS idx_obs_device_time_dest ON observations(device_id, observed_at_unix_nano, destination, bytes, connections);`
    - `CREATE INDEX IF NOT EXISTS idx_changes_status_risk ON behavioral_changes(status, risk, created_at_unix_nano);`
    - `CREATE INDEX IF NOT EXISTS idx_changes_risk_status ON behavioral_changes(risk, status, created_at_unix_nano);`
    - `CREATE INDEX IF NOT EXISTS idx_baselines_device_version ON baseline_snapshots(device_id, format_version);`
  - [x] Demonstrates measurable reduction in query execution time for multi-day observation summaries on large test databases (>100,000 observations): benchmark verified at 16.2 ms/op (306 allocs/op) on 100k rows.
- [x] Prepared statement and connection management:
  - [x] Maintain reusable prepared statements for frequent batch insertions and metric rollups via `StatementCache`, eliminating repeated SQL parsing overhead.
  - [x] Fine-tune SQLite connection pool limits and busy-wait timeouts (`ConfigureOptimizedSQLite` setting 10,000ms busy wait timeout, WAL journal mode, NORMAL synchronous mode, and 32MB cache) to eliminate database lock contention under simultaneous capture ingestion and dashboard polling.
- [x] Collector memory optimization:
  - [x] Implement opportunistic buffer compaction and slice truncation in `StreamingBuffer` during traffic lulls, releasing unused capacity back to the Go runtime.
  - [x] Validate that long-running idle capture processes maintain an RSS footprint below 35 MB without creeping upward (verified HeapAlloc 0.43 MB / Sys 17.78 MB).
- [x] Backend benchmark tests confirm zero performance regressions and reduced query latencies (`sqlite_optimization_test.go`, `streaming_compaction_test.go`).

Files expected:
- `internal/store/sqlite_observation.go`
- `internal/store/sqlite_change.go`
- `internal/store/sqlite_baseline.go`
- `internal/store/sqlite_helpers.go`
- `internal/collect/streaming_packet.go`
- `internal/collect/streaming_packet_test.go`
- `docs/kanban/week-9.md`

---

### W9-03 task details

Description: Harden network collection adapters, packet decoders, and storage layers against real-world edge cases including network interface disconnects, OS sleep/wake cycles, corrupted PCAP headers, and disk-full errors.

Acceptance criteria:
- Interface disconnect and sleep/wake resilience:
  - When the monitored physical network interface temporarily loses carrier signal (e.g. Wi-Fi reconnection, laptop lid close/open, or cable re-plug), the collector supervisor detects socket EOF or interface read errors, enters a bounded retry backoff, and automatically rebinds when the interface becomes ready.
  - Logs informative, throttled status messages without spamming error logs or terminating the Sentinel daemon.
- Defensive PCAP and packet decoding:
  - Parser gracefully handles truncated packet slices, malformed Ethernet/IP frame headers, non-standard link types (e.g., Linux Cooked v2), and invalid TCP/UDP options without panics or memory leaks.
  - Malformed packets are counted in a dedicated diagnostics telemetry counter (`malformedPackets`) and dropped cleanly.
- Storage edge-case resilience:
  - Detects SQLite disk-full (`SQLITE_FULL`) and read-only (`SQLITE_READONLY`) conditions gracefully.
  - If disk space is exhausted, gracefully buffers pending observations up to memory limits, rejects new non-critical writes with clear HTTP `507 Insufficient Storage` error responses, and warns the operator in the diagnostics telemetry endpoint.
- Unit and chaos simulation tests verify interface reconnect recovery, malformed packet tolerance, and storage exhaustion error handling.

Files expected:
- `internal/collect/pcap_decoder.go`
- `internal/collect/pcap_decoder_test.go`
- `internal/collect/streaming_packet.go`
- `internal/collect/supervisor.go`
- `internal/store/sqlite_helpers.go`
- `internal/store/sqlite_error_test.go`
- `internal/health/diagnostics.go`
- `docs/kanban/week-9.md`

---

### W9-04 task details

Description: Perform an exhaustive user experience and accessibility polish pass, standardizing copy and terminology across all screens, adding technical explainer tooltips, and ensuring full WCAG 2.1 AA compliance.

Acceptance criteria:
- Terminology harmonization:
  - Ensure uniform language across all UI panels, modals, and exported reports:
    - Standardize on "Open findings" (never "Active alerts" or "Unresolved anomalies").
    - Standardize on "Discovered devices" and "Grouped device identities".
    - Standardize on "Observed communication destinations".
    - Standardize on "Baseline version history" and "Continuous drift proposals".
- Contextual explainer tooltips and micro-copy:
  - Add interactive tooltips for technical terms and protocol abbreviations across the UI (e.g., explaining mDNS, LLMNR, ARP, NetFlow v5, EUI-64, and ICMP in plain language for small-network operators).
  - Clear explanations beside device category classifications detailing *why* a device is classified as a laptop, printer, IoT device, or marked "Unknown".
  - Add clear hover tooltips on all severity badges explaining risk criteria.
- Deep accessibility audit (WCAG 2.1 AA):
  - 100% keyboard accessibility: all interactive controls (buttons, links, form inputs, modal dismissals, accordion headers) are focusable with clearly visible, high-contrast focus rings.
  - Focus trapping and restoration: all modals (`ReviewDialog`, `NotesEditor`, `Settings`, confirmation dialogs) trap focus when open and restore focus to the triggering element upon dismissal.
  - ARIA markup and live regions: dynamic state updates (live packet rates, new findings, toast notifications, status saves) announce clearly to screen readers via `aria-live="polite"`.
  - Contrast ratios meet or exceed 4.5:1 for standard text and 3:1 for large text / graphical borders in both light and dark themes.

Files expected:
- `frontend/src/pages.tsx`
- `frontend/src/Settings.tsx`
- `frontend/src/DiagnosticsPanel.tsx`
- `frontend/src/components/Tooltip.tsx`
- `frontend/src/components/Tooltip.css`
- `frontend/src/components/BaselineComparison/BaselineComparison.tsx`
- `frontend/src/components/NotesEditor/NotesEditor.tsx`
- `frontend/src/test/accessibility.test.tsx`
- `docs/kanban/week-9.md`

---

### W9-05 task details

Description: Refine the ergonomics, flag conventions, ANSI terminal formatting, and progress indicators across the entire Sentinel CLI suite.

Acceptance criteria:
- Standardized CLI flag conventions across all five binaries (`sentinel`, `sentinel-prune`, `report-summary`, `benchmark-stream`, `evaluate-benchmark`):
  - Standard flags supported consistently: `-help` / `--help`, `-version` / `--version`, `-config <path>`, `-db <path>`, `-json`, and `-verbose`.
  - Consistent flag syntax: supports both single dash (`-flag`) and double dash (`--flag`) transparently.
- Rich ANSI terminal output:
  - Uses subtle, professional ANSI terminal styling: colored severity badges (green for success, yellow for warning/medium, red for high/critical), bold headers, and dim muted metadata.
  - Automatically disables color and formatting when stdout is not a TTY (piped to another command or file) or when `NO_COLOR=1` is set.
- Progress indicators for batch commands:
  - `sentinel-prune`: displays an interactive progress bar showing row deletion progress across batched transactions.
  - `benchmark-stream`: displays live packet throughput and memory usage counters during stress tests.
  - `evaluate-benchmark`: displays execution phase indicators (training, evaluation, scoring) with timing breakdowns.
- Standardized exit codes:
  - `0`: Successful execution.
  - `1`: Operational error (database lock, network timeout, capture failure).
  - `2`: Configuration or argument error (invalid flag, missing required parameter, unreadable file).
- Unit and CLI invocation tests verify flag parsing, color suppression, progress updates, and exit code accuracy.

Files expected:
- `cmd/sentinel/main.go`
- `cmd/sentinel-prune/main.go`
- `cmd/report-summary/main.go`
- `cmd/benchmark-stream/main.go`
- `cmd/evaluate-benchmark/main.go`
- `internal/cli/term.go`
- `internal/cli/term_test.go`
- `docs/kanban/week-9.md`

---

### W9-06 task details

Description: Perform comprehensive codebase cleanup, retire deprecated code paths and orphaned styles, eliminate duplication in shared utilities, and enforce strict zero-warning static analysis.

Acceptance criteria:
- Dead code and artifact elimination:
  - Search for and delete unused functions, unreferenced struct fields, legacy mock helpers, and commented-out code blocks across Go packages.
  - Audit `frontend/package.json` to prune unused dependencies, and remove unused CSS selectors across `frontend/src/`.
- Utility consolidation:
  - Consolidate redundant IP address normalization, subnet masking, and MAC formatting routines between `internal/collect`, `internal/core`, `internal/baseline`, and `internal/discovery` into a unified `internal/netutil` package.
  - Consolidate common date/time formatting and duration parsing helpers into a shared package.
- Static analysis and lint enforcement:
  - Go: runs `golangci-lint` (or `go vet`, `staticcheck`, `revive`) with strict rules: mandatory comments on all exported types/functions, error wrapping with `%w`, checking all error returns, and zero unhandled errors.
  - TypeScript/React: runs `npm run lint` with strict TypeScript rules: zero `any` types, exhaustive `switch` statements, and compliant React hook dependencies.
- Regression verification:
  - Full backend test suite (`go test ./...`) passes with zero failures.
  - Frontend test suite (`npm test`) and production build (`npm run build`) pass with zero warnings.

Files expected:
- `internal/netutil/ip.go`
- `internal/netutil/ip_test.go`
- `internal/netutil/mac.go`
- `internal/netutil/mac_test.go`
- `internal/core/types.go`
- `internal/collect/collector.go`
- `frontend/package.json`
- `frontend/src/api/types.ts`
- `docs/kanban/week-9.md`

---

### W9-07 task details

Description: Compile an exhaustive operational troubleshooting guide, verify packaging reproducibility, and execute final delivery validation for the completed project.

Acceptance criteria:
- Comprehensive troubleshooting manual in `docs/troubleshooting.md`:
  - Detailed diagnostic workflows and error resolution for:
    - Npcap installation, driver binding, and administrative capture permissions on Windows.
    - Linux socket privileges (`CAP_NET_RAW`, `CAP_NET_ADMIN`) and systemd service sandboxing.
    - Docker container networking limitations (host network mode vs. port mapping, bridge limitations).
    - Port collisions (loopback port `8080` or `5173` occupied by other applications).
    - SQLite database locking (`database is locked`, WAL journal synchronization, and stale locks).
    - Webhook delivery failures, firewall blocks, and timeout tuning.
- One-click launcher hardening:
  - Verify that `start.cmd` and `start.sh` handle unexpected termination, port preflight checks, missing dependencies, and clean child process shutdown reliably without leaving orphaned background processes.
- Final project delivery check:
  - Complete check ensuring `README.md`, all `docs/kanban/` milestones, architecture documents, and licenses are consistent and up to date.
  - Working directory is clean, and automated release scripts confirm the build is ready for public distribution and oral defense.

Files expected:
- `docs/troubleshooting.md`
- `start.cmd`
- `start.sh`
- `README.md`
- `docs/kanban/week-9.md`

---

### W9-08 task details

**Priority:** High

Description: Extend the existing webhook notification system with user-configurable email
delivery. Prevent alert overload by sending immediate emails only for qualifying findings,
grouping lower-severity findings into periodic summaries, and delivering on-demand or scheduled
behavioral audits separately. The manager operates Sentinel's website; Sentinel's backend sends
messages through a configured SMTP sender account. Recipients read and reply using their usual
email client, such as Gmail. This task is planned work, not a claim that email delivery already exists.

User workflow:
1. The manager configures a sender account, their own alert-recipient and Reply-To addresses,
   an IT recipient, and the monitored network's display name in Sentinel's website. Sentinel
   does not automatically own an email address; sending uses the configured account/provider.
2. After the manager learns and approves a laptop baseline, a qualifying deviation causes
   Sentinel's backend to email the manager. Lower-severity findings can appear in a digest
   instead; a routine traffic spike does not bypass the configured severity threshold.
3. The manager opens Sentinel's website, compares normal and observed traffic, optionally
   requests an AI explanation, and records investigation notes.
4. The manager chooses the report period and IT recipient, reviews the destination and summary,
   then clicks **Send audit report**. The backend generates and emails the report from the
   configured Sentinel sender account to IT. No manual Gmail composition or attachment is needed.
5. IT receives the report in their ordinary email inbox. Clicking Reply addresses a new message
   from IT's own account to the manager's configured Reply-To address. IT writes and sends that
   reply manually; Sentinel does not relay it, read the inbox, or save the conversation.
6. Scheduled reports use the same delivery path after the manager explicitly enables a schedule
   and its recipients. The manager can alternatively export a report and email it manually
   outside Sentinel; that external delivery is not tracked by the application.

Acceptance criteria:
- Website configuration:
  - Add Settings controls for sender address/display name, manager name and Reply-To address,
    network display name, per-channel recipients, SMTP server, port, authentication, and encrypted transport.
  - Validate addresses and require a sender supported by the configured SMTP account/provider.
    Keep the SMTP credentials separate from the manager's Reply-To address.
  - Allow users to enable immediate alerts, finding digests, and audit reports independently.
  - Provide a **Send test email** action with clear success or failure feedback.
  - Protect saved credentials and never return passwords through API responses or logs.
- Immediate finding alerts:
  - Default to High and Critical findings; allow users to change the minimum severity.
  - Include device identity, severity, assessment reasons, detection time, and a link to the finding.
  - Suppress repeated notifications for the same event during a configurable cooldown.
  - Apply a configurable email rate limit.
  - Include findings deferred by the rate limit in the next enabled digest, with their deferred
    status visible on the website. If digests are disabled, retain and clearly display deferred
    outcomes rather than implying those findings were delivered.
  - Allow a meaningful severity escalation to qualify for a new notification, subject to the rate limit.
- Grouped finding digests:
  - Support daily and weekly schedules.
  - Summarize findings by device, severity, and review status rather than sending one email per finding.
  - Include lower-severity findings and any alerts deferred by rate limits.
  - Clearly distinguish new findings from previously reported findings.
  - Keep every individual finding available on the website.
- On-demand and scheduled audit delivery:
  - Provide a **Send audit report** action on the website with a report-period selector,
    recipient confirmation, optional handoff message, and visible queued/success/failure feedback.
  - Sending now must not require enabling a recurring schedule or changing its next due time.
  - Reuse the existing audit generator and consistent database snapshot.
  - Send a readable email summary with the generated HTML audit attached.
  - Include the report period, inventory, baseline comparisons, deviations, and resolution metrics.
  - Keep the audit schedule separate from the finding-digest schedule.
- Email identity and IT follow-up:
  - Set From to the configured sender, To to the selected recipient(s), and Reply-To to the
    manager's configured address. Show these destinations clearly before sending.
  - Identify the requesting manager and monitored network, include the investigation notes
    and requested follow-up where supplied, and label scheduled versus manager-requested reports.
  - Use subjects that distinguish a finding alert, grouped findings digest, and audit report.
  - Explain that IT replies manually in their email client and that those replies are outside
    Sentinel. Do not imply an in-application chat, inbox, or automatic investigation resolution.
  - Validate that website links use a configured recipient-reachable base URL; do not assume
    the manager's localhost address works on IT's computer. Reports remain readable as attachments.
- Delivery status and reliability:
  - Persist schedules and pending deliveries across restarts.
  - Track queued, deferred, accepted by mail server, and failed outcomes.
  - Retry temporary failures with bounded backoff and clearly report permanent failures.
  - Reduce duplicate delivery through stable message identifiers and persisted delivery records.
  - Explain that mail-server acceptance does not confirm inbox placement or that a person read the email.
  - Preserve existing webhook delivery and track email outcomes separately.
- Verification:
  - Test recipient validation, severity filtering, cooldowns, rate limits, grouping, escalation,
    retries, and restart recovery.
  - Test SMTP rejection, authentication failure, and timeout handling.
  - Verify receipt in a controlled mailbox and confirm the audit attachment matches the generated report.
  - Verify alert delivery to a manager test inbox and send-now audit delivery to an IT test inbox.
    Inspect From, To and Reply-To headers; manually reply from IT's email client and confirm
    the manager receives the reply from IT's account, without passing through Sentinel.
  - Verify requester/network context, investigation notes, recipient confirmation, reachable links,
    and independence of send-now, finding-digest and audit schedules.
  - Ensure automated tests and simulation use controlled receivers without emailing real users.

Files expected:
- `internal/alert/` and `internal/report/` email delivery and scheduling integration
- `internal/config/`, `internal/store/`, and `internal/httpapi/` configuration, persistence and APIs
- `frontend/src/` notification configuration, test-email/send-audit controls and delivery status
- Automated backend/frontend tests and controlled delivery verification
- `docs/deployment.md` and `docs/troubleshooting.md` email setup and failure guidance

---

## Week 9 Acceptance Criteria

- Frontend production build completes without bundle size warnings; views load smoothly without layout shifts.
- SQLite queries for large historical observation datasets run with optimized composite indexes and prepared statements.
- Packet collection survives temporary interface loss, sleep/wake cycles, and malformed frames without crashing.
- UI terminology is unified; technical explainer tooltips clarify network metadata; WCAG 2.1 AA accessibility is verified.
- All five CLI utilities feature consistent flags, elegant ANSI formatting, progress bars, and standardized exit codes.
- Dead code and orphaned styles are purged; shared network utilities are consolidated; static analysis reports zero warnings.
- Exhaustive operational troubleshooting guide is published, and one-click startup scripts operate cleanly and idempotently.
- Configurable email alerts, grouped finding digests and scheduled audit attachments are verified
  against a controlled mailbox, with rate limits, durable delivery state and existing webhooks preserved.
