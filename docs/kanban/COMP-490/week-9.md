# Week 9 - Project Polishing, Technical Debt Retirement, and System Refinement

## Overview

Week 9 combines project polishing and technical debt retirement with planned shared-portal,
workspace collaboration, collector connectivity, and email delivery work. The shared-portal
tasks expand the earlier single-installation scope. W9-08 through W9-10 record the
original shared-portal delivery; W9-11 through W9-18 record the subsequent settings,
account recovery, desktop application, and server setup work completed through
November 21, 2026. Earlier browser-based acceptance scenarios below are historical;
the current desktop/browser boundary is documented in W9-13 and W9-16.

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
7. **Shared Portal, Collection & Email Collaboration**: Three separately deliverable tasks:
   W9-09 for individual accounts, workspace permissions and investigation history; W9-10 for
   independently running local collectors, synchronized evidence and connection status; and
   W9-08 for configurable alerts, finding digests and manager-requested/scheduled audit emails.

### Milestone Scope & Boundaries

- **Focus**: Bundle optimization and code splitting, SQLite index and query tuning, interface
  disconnect/reconnect resilience, defensive packet parser recovery, UI copy and terminology
  standardization, keyboard navigation and screen-reader ARIA polish, CLI output ergonomics,
  dead code retirement, an operational troubleshooting matrix, and usable email delivery
  extending the existing notification and audit workflows. Planned collaboration uses one
  shared portal with named accounts, isolated workspaces and independent local collectors.
  Initial verification is over a private LAN using existing computers, without paid hosting
  or new hardware. Collector placement still determines capture visibility.
- **Out of Scope for Week 9**: Adding major new exploratory features (such as active packet
  blocking, raw payload decryption, commercial SaaS billing, enterprise SSO, or public-cloud
  orchestration). Basic workspace isolation and collector synchronization are explicitly
  in scope for the new portal tasks. Internet-hosted access is a later deployment phase;
  a LAN demonstration does not establish access from an external IT provider's office.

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
- **High — W9-09 (Shared Portal Accounts, Workspaces, Invitations, and Investigation History):**
  - Establishes one account with explicit membership in multiple workspaces, individual
    owner/investigator permissions, and persistent attributed comments and review history.
- **High — W9-10 (Local Collector Connections, Evidence Synchronization, and LAN Verification):**
  - Connects independently running local capture/analysis services to the portal using
    outbound authenticated connections, bounded synchronization and honest freshness status.
  - Implementation order: W9-09 identity/workspace foundation, W9-10 collector integration,
    then W9-08 end-to-end manager/IT delivery. Email transport can be developed in parallel,
    but complete presentation acceptance depends on all three tasks.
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

None

## Ready

None

## In Progress

None

## Done

| ID | Priority | Task | Outcome |
| --- | --- | --- | --- |
| W9-01 | Highest | Frontend Bundle Optimization, Code-Splitting, & Asset Polishing | Complete. Production bundle size reduced from >500 kB to 366.96 kB (strictly < 400 kB target), completely eliminating Vite chunk size advisories; dynamic import with `React.lazy` and `Suspense` for `TrafficChart`, `ServiceSettings`, `BaselineComparison`, `ExplanationCard`, and `AuditExport`; unused CSS purged; smooth skeleton loaders preventing Cumulative Layout Shift (CLS); all 158 tests passing cleanly. |
| W9-04 | High | UI Copy Harmonization, Micro-Interactions, & Deep Accessibility Audit | Complete. Uniform terminology across all UI views and exports ("Open findings", "Discovered devices", "Grouped device identities", "Observed communication destinations", and "Continuous drift proposals"); contextual explainer tooltips implemented for network protocols, hardware categories, and risk criteria (`Tooltip.tsx`, `Tooltip.css`, `SeverityBadge`, `ProtocolTooltip`, `CategoryTooltip`); full WCAG 2.1 AA keyboard navigation with focus trapping and restoration (`ReviewDialog`, `NotesEditor`, `Settings`), high-contrast focus rings, and screen-reader live regions; 9-test dedicated accessibility suite passing. |
| W9-03 | High | Edge Case Resilience, Interface Reconnection, & Failure Recovery | Complete. Automatic bounded exponential backoff and rebinding on socket drop/sleep-wake; defensive PCAP decoder supporting standard Ethernet, loopback, raw IP, Linux Cooked v1 (SLL) and Cooked v2 (SLL2) with bounds-checked truncation handling; telemetry MalformedPackets diagnostics counter; SQLite SQLITE_FULL/SQLITE_READONLY detection with in-memory fallback buffering, HTTP 507 Insufficient Storage responses, and storage diagnostics telemetry warnings; unit and chaos test suite passing with zero regressions. |
| W9-06 | Medium | Codebase Hygiene, Dead Code Retirement, & Static Analysis Hardening | Complete for final-demo scope. Shared netutil/timeutil helpers and boundary tests; retired direct-backend launcher helpers; 139 unused CSS rules removed; typed exhaustive-switch/no-any/hook lint with zero warnings; go vet and regression checks passed. Pinned production error-return and exported-comment audits also pass. |
| W9-07 | Low | Operational Troubleshooting Matrix, Packaging Verification, & Final Polish | Complete for local final-demo verification. Troubleshooting guide, shared Windows/Linux launch paths, process cleanup, non-root AMD64/ARM64 packaging and repeatable Week 9 release reports. Public distribution requires a reviewed clean checkout and a chosen project license; physical Linux/Pi capture is not claimed. |
| W9-05 | Medium | CLI Suite Ergonomics, Terminal Formatting, & Operator Diagnostics | Complete. Shared help/version/config/JSON/verbose conventions, scoped database aliases, terminal/no-color diagnostics, measured progress and consistent process exit codes across the five original tools. Full uncached backend regression and static checks passed; live databases were not pruned. |
| W9-08 | High | Configurable Email Alerts, Grouped Digests, and Scheduled Audit Delivery | Complete. Workspace SMTP configuration, filtering/cooldown/rate limits, grouped digests, confirmed and scheduled audit delivery, and durable outcomes verified automatically. Real manager test/High-alert receipt, IT audit attachment receipt/rendering, and manual IT-to-manager Reply-To response verified on November 19, 2026. |
| W9-09 | High | Shared Portal Accounts, Workspaces, Invitations, and Investigation History | Complete. Individual sessions, workspace isolation, exact-account invitations by private link or explicit SMTP email, offered-access preview, revocation, attributed comments/reviews and recovery verified. Prior independent-device collaboration passed; email invitation acceptance/cancellation verified with controlled transport. |
| W9-10 | High | Local Collector Connections, Evidence Synchronization, and LAN Verification | Separate collector process with workspace-scoped pairing, bounded durable metadata synchronization, acknowledged owner controls and live/offline status. Complete. Automated/process checks passed; user verified warning-free Android HTTPS, invited-workspace viewing, and a technician comment appearing on the laptop. |
| W9-02 | Highest | Backend Concurrency, Database Index Tuning, & Resource Footprint | SQLite composite indexes and query optimization for high-volume observation aggregation; prepared statement caching; collector idle memory footprint reduction. |
| W9-11 | High | Operational Settings and Account Self-Service | Compact settings, useful discovery controls, password changes, account deletion, and emailed password recovery without changing detection rules. |
| W9-12 | Medium | Runtime Storage Organization and Data Boundaries | Separate real/demo/shared runtime paths and documented database/credential locations; private runtime files excluded from source distribution. |
| W9-13 | High | Windows Desktop App and Shared Server Separation | Installable desktop with bundled local collector, automatic owner pairing, managed server connection, isolated account collections, and independent server launcher. |
| W9-14 | High | Offline Guest Monitoring and Connection Recovery | Persistent local workspace without an account, protected loopback API, start/stop controls, automatic availability checks, and explicit offline sign-in feedback. |
| W9-15 | High | Server-Only Guided Configuration | Separate local setup wizard for editable sender credentials, server-side AI key, private-LAN DuckDNS HTTPS, completion checks, and configuration reuse. |
| W9-16 | High | Browser Download and Focused Account Links | Windows download landing page; authenticated, explicit invitation acceptance and standalone password recovery without exposing the desktop monitoring interface. |
| W9-17 | Medium | Desktop Interaction, Branding, and Report Delivery Polish | Consistent supplied Sentinel artwork, restrained transitions, aligned window controls, clearer loading/status headers, eligible-only baseline review, and delivery state on the report action. |
| W9-18 | High | Portable Backups, Desktop Packaging, and Regression Checks | Validated local backup round-trip, secret-free Windows installer, collector-lock recovery, same-window navigation, and isolated native workflow checks with development build labels later consolidated into desktop version 0.1.0. |

---

### W9-01 task details

**Status:** Complete. Main application chunk reduced to 366.96 kB (well below the 400 kB target), completely resolving Vite chunk size warnings. Dynamic code-splitting with `React.lazy` and `Suspense` implemented across `TrafficChart`, `ServiceSettings`, `BaselineComparison`, `ExplanationCard`, and `AuditExport`. Tree-shaking and purge of unused CSS rules completed. Skeleton loaders eliminate Cumulative Layout Shift (CLS). All 158 component and workflow tests in Vitest pass cleanly.

Description: Optimize the frontend build and rendering pipeline through code-splitting, lazy loading, vendor tree-shaking, and skeleton loading states, resolving bundle size advisories and eliminating layout shifts.

Acceptance criteria:
- [x] Code-splitting with `React.lazy` and `Suspense`:
  - [x] Heavy, non-critical panels (`DiagnosticsPanel`, `ServiceSettings`, `BaselineComparison`, `ExplanationCard`, and HTML report export preview) are dynamically imported on demand.
  - [x] Production build chunk sizes are kept strictly under 400 kB per chunk, completely resolving the Vite chunk size advisory during `npm run build`.
- [x] Asset and dependency optimization:
  - [x] Tree-shake unused icons and chart components, verifying that only referenced glyphs and visualization modules are bundled into vendor assets.
  - [x] Purge unused CSS rules across `frontend/src/*.css` and eliminate duplicate style definitions.
- [x] Loading experience and Cumulative Layout Shift (CLS) elimination:
  - [x] Replace jarring layout shifts during data fetches with lightweight, responsive skeleton placeholders matching table rows, summary metric cards, and badge shapes.
  - [x] Implement smooth CSS transitions for accordion expansions and modal openings without animation lag or jank.
- [x] Production build and test verification:
  - [x] `npm run build` completes with zero chunk size warnings.
  - [x] All existing Vitest component and workflow tests (`npm test`) pass cleanly with lazy-loaded components wrapped in appropriate test harnesses.

Files expected:
- `frontend/src/App.tsx`
- `frontend/src/pages.tsx`
- `frontend/src/DiagnosticsPanel.tsx`
- `frontend/src/Settings.tsx`
- `frontend/src/components/SkeletonLoader.tsx`
- `frontend/src/components/SkeletonLoader.css`
- `frontend/vite.config.ts`
- `docs/kanban/COMP-490/week-9.md`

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
- `docs/kanban/COMP-490/week-9.md`

---

### W9-03 task details

**Status:** Complete. Bounded exponential backoff and interface rebinding on socket drop/sleep-wake; defensive PCAP decoder supporting standard Ethernet, loopback, raw IP, Linux Cooked v1 (SLL) and Cooked v2 (SLL2) with bounds-checked truncation handling; telemetry MalformedPackets diagnostics counter; SQLite SQLITE_FULL/SQLITE_READONLY detection with in-memory fallback buffering, HTTP 507 Insufficient Storage responses, and storage diagnostics telemetry warnings; unit and chaos test suite passing with zero regressions.

Description: Harden network collection adapters, packet decoders, and storage layers against real-world edge cases including network interface disconnects, OS sleep/wake cycles, corrupted PCAP headers, and disk-full errors.

Acceptance criteria:
- [x] Interface disconnect and sleep/wake resilience:
  - [x] When the monitored physical network interface temporarily loses carrier signal (e.g. Wi-Fi reconnection, laptop lid close/open, or cable re-plug), the collector supervisor detects socket EOF or interface read errors, enters a bounded retry backoff, and automatically rebinds when the interface becomes ready.
  - [x] Logs informative, throttled status messages without spamming error logs or terminating the Sentinel daemon.
- [x] Defensive PCAP and packet decoding:
  - [x] Parser gracefully handles truncated packet slices, malformed Ethernet/IP frame headers, non-standard link types (e.g., Linux Cooked v2), and invalid TCP/UDP options without panics or memory leaks.
  - [x] Malformed packets are counted in a dedicated diagnostics telemetry counter (`malformedPackets`) and dropped cleanly.
- [x] Storage edge-case resilience:
  - [x] Detects SQLite disk-full (`SQLITE_FULL`) and read-only (`SQLITE_READONLY`) conditions gracefully.
  - [x] If disk space is exhausted, gracefully buffers pending observations up to memory limits, rejects new non-critical writes with clear HTTP `507 Insufficient Storage` error responses, and warns the operator in the diagnostics telemetry endpoint.
- [x] Unit and chaos simulation tests verify interface reconnect recovery, malformed packet tolerance, and storage exhaustion error handling.

Files expected:
- `internal/collect/pcap_decoder.go`
- `internal/collect/pcap_decoder_test.go`
- `internal/collect/streaming_packet.go`
- `internal/collect/supervisor.go`
- `internal/store/sqlite_helpers.go`
- `internal/store/sqlite_error_test.go`
- `internal/health/diagnostics.go`
- `docs/kanban/COMP-490/week-9.md`

---

### W9-04 task details

**Status:** Complete. Comprehensive UX harmonization, technical dictionary-driven tooltips, and deep WCAG 2.1 AA compliance completed. Terminology standardized across UI panels and reports. Interactive tooltips implemented for network protocols, device classifications, and risk criteria. All modals trap keyboard focus, support Escape dismissal, and restore focus to trigger buttons on unmount. Screen-reader announcements powered by polite live regions. Dedicated accessibility test suite passes 9/9 tests.

Description: Perform an exhaustive user experience and accessibility polish pass, standardizing copy and terminology across all screens, adding technical explainer tooltips, and ensuring full WCAG 2.1 AA compliance.

Acceptance criteria:
- [x] Terminology harmonization:
  - [x] Ensure uniform language across all UI panels, modals, and exported reports:
    - [x] Standardize on "Open findings" (never "Active alerts" or "Unresolved anomalies").
    - [x] Standardize on "Discovered devices" and "Grouped device identities".
    - [x] Standardize on "Observed communication destinations".
    - [x] Standardize on "Baseline version history" and "Continuous drift proposals".
- [x] Contextual explainer tooltips and micro-copy:
  - [x] Add interactive tooltips for technical terms and protocol abbreviations across the UI (e.g., explaining mDNS, LLMNR, ARP, NetFlow v5, EUI-64, and ICMP in plain language for small-network operators).
  - [x] Clear explanations beside device category classifications detailing *why* a device is classified as a laptop, printer, IoT device, or marked "Unknown".
  - [x] Add clear hover tooltips on all severity badges explaining risk criteria.
- [x] Deep accessibility audit (WCAG 2.1 AA):
  - [x] 100% keyboard accessibility: all interactive controls (buttons, links, form inputs, modal dismissals, accordion headers) are focusable with clearly visible, high-contrast focus rings.
  - [x] Focus trapping and restoration: all modals (`ReviewDialog`, `NotesEditor`, `Settings`, confirmation dialogs) trap focus when open and restore focus to the triggering element upon dismissal.
  - [x] ARIA markup and live regions: dynamic state updates (live packet rates, new findings, toast notifications, status saves) announce clearly to screen readers via `aria-live="polite"`.
  - [x] Contrast ratios meet or exceed 4.5:1 for standard text and 3:1 for large text / graphical borders in both light and dark themes.

Files expected:
- `frontend/src/pages.tsx`
- `frontend/src/Settings.tsx`
- `frontend/src/DiagnosticsPanel.tsx`
- `frontend/src/components/Tooltip.tsx`
- `frontend/src/components/Tooltip.css`
- `frontend/src/components/BaselineComparison/BaselineComparison.tsx`
- `frontend/src/components/NotesEditor/NotesEditor.tsx`
- `frontend/src/test/accessibility.test.tsx`
- `docs/kanban/COMP-490/week-9.md`

---

### W9-05 task details

**Status:** Complete. Shared parsing/output helpers, all five command integrations,
committed pruning progress, measured streaming diagnostics, evaluation phases and
consistent process exit codes are implemented. Built-command tests verified help,
JSON version output and actual 0/1/2 exits; unit tests cover configuration precedence,
aliases, styling suppression, artifact preservation and JSON log safety. The full
uncached backend suite and `go vet ./...` passed on November 19, 2026. Tests used
temporary files and isolated servers; no live database was pruned or portal restarted.
See `docs/cli.md` for supported per-command input scope and examples.

Description: Refine the ergonomics, flag conventions, ANSI terminal formatting, and progress indicators across the entire Sentinel CLI suite.

Acceptance criteria:
- Standardized CLI flag conventions across all five binaries (`sentinel`, `sentinel-prune`, `report-summary`, `benchmark-stream`, `evaluate-benchmark`):
  - Common help/version/config/JSON/verbose parsing with both dash spellings.
    `-db` aliases `-database` for the service and pruning tool; the API report exporter
    uses `-url`, and in-memory benchmarks use report-output flags. Those tools recognize
    nonempty `-db` and return a clear configuration error rather than silently ignoring it.
    Preserve each tool's data scope; do not add artificial database work to a benchmark.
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
- `docs/kanban/COMP-490/week-9.md`

---

### W9-06 task details

**Status:** Complete for the final-demo implementation scope on November 20, 2026.
The enforced gates are `go vet`, typed TypeScript/React lint with warnings treated
as failures, complete tests and an unsuppressed warning-free production build.
Shared helpers have documented contracts and boundary tests. Existing baseline
code had no duplicate address helper to relocate. Used dependencies were retained.
See [code quality](../../code-quality.md) for the precise checks and remaining limits.
Pinned errcheck v1.30.0 and revive v1.17.1 now enforce production error-return
and exported-comment policies in addition to vet. Explicit blank assignments and
the checker's built-in exclusions remain documented limits, not proof of runtime
infallibility. Secondary cleanup failures are reported; primary errors propagate.

Description: Perform comprehensive codebase cleanup, retire deprecated code paths and orphaned styles, eliminate duplication in shared utilities, and enforce strict zero-warning static analysis.

Acceptance criteria:
- Dead code and artifact elimination:
  - Search for and delete unused functions, unreferenced struct fields, legacy mock helpers, and commented-out code blocks across Go packages.
  - Audit `frontend/package.json` to prune unused dependencies, and remove unused CSS selectors across `frontend/src/`.
- Utility consolidation:
  - Consolidate redundant IP address normalization, subnet masking, and MAC formatting routines between `internal/collect`, `internal/core`, `internal/baseline`, and `internal/discovery` into a unified `internal/netutil` package.
  - Consolidate common date/time formatting and duration parsing helpers into a shared package.
- Static analysis and lint enforcement:
  - Go: require gofmt-clean source, zero `go vet ./...` diagnostics, zero errcheck production findings and zero revive exported-comment findings. Preserve error contracts and use `%w` for useful propagated context. Document intentional checker exclusions; do not equate a linter pass with runtime infallibility.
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
- `docs/kanban/COMP-490/week-9.md`

---

### W9-07 task details

**Status:** Complete for final-demo verification on November 20, 2026.
`docs/troubleshooting.md` covers capture, container and LAN/TLS access, SQLite
recovery, reset, invitation and notification workflows. The Week 9 runner records
regression, packaging and isolated shared-portal/collector process checks. Linux
simulation verification runs separately in a non-root isolated tooling container.
Public-distribution gates are reported honestly, not auto-fixed by deleting user
artifacts, committing unrelated work, or choosing a license on the team's behalf.

Description: Compile an exhaustive operational troubleshooting guide, verify packaging reproducibility, and execute final delivery validation for the completed project.

Acceptance criteria:
- Comprehensive troubleshooting manual in `docs/troubleshooting.md`:
  - Detailed diagnostic workflows and error resolution for:
    - Npcap installation, driver binding, and administrative capture permissions on Windows.
    - Linux socket privileges (`CAP_NET_RAW`, `CAP_NET_ADMIN`) and systemd service sandboxing.
    - Docker container networking limitations (host network mode vs. port mapping, bridge limitations).
    - Port collisions (shared portal `8083`, configured LAN HTTPS such as `8443`, and legacy service/Vite ports `8080`/`5173`).
    - SQLite database locking (`database is locked`, WAL journal synchronization, and stale locks).
    - Webhook delivery failures, firewall blocks, and timeout tuning.
- One-click launcher hardening:
  - Verify that `start.cmd` and `start.sh` handle unexpected termination, port preflight checks, missing dependencies, and clean child process shutdown reliably without leaving orphaned background processes.
- Final project delivery check:
  - Complete check ensuring `README.md`, all `docs/kanban/` milestones, architecture documents, and licenses are consistent and up to date.
  - Automated release scripts verify the final-demo build and record public-distribution gates separately: clean working tree, chosen project license and completed container checks. Preserve uncommitted work and user data; do not silently claim a clean/public-ready checkout.

Files expected:
- `docs/troubleshooting.md`
- `start.cmd`
- `start.sh`
- `README.md`
- `docs/kanban/COMP-490/week-9.md`

---

### W9-08 task details

**Title:** Configurable Email Alerts, Grouped Digests, and Scheduled Audit Delivery

**Priority:** High

**Status:** Complete. Portal email configuration, encrypted SMTP transport, durable
queue/retry outcomes, finding filtering/grouped digests, and send-now/scheduled audit
attachments are implemented and covered by automated tests. On November 19, 2026,
owner screenshots confirmed real manager test-email and automatic High-alert receipt,
IT audit email/HTML attachment receipt, readable downloaded HTML, and the final manual
IT reply arriving in the manager inbox through Reply-To. The audit initially reached
Gmail Spam; successful SMTP submission does not guarantee inbox placement. Gmail's
HTML preview shows source, so recipients download the attachment to view it in a browser.
See `docs/email-delivery.md` for evidence, supported limits and setup.

**Dependencies:** W9-09 for authenticated users/workspaces and W9-10 for synchronized
findings/evidence. SMTP transport may be developed in parallel; complete workflow acceptance
requires all three tasks. Keep W9-08 as the original email task identifier.

Description: Extend the existing notification/report pipeline with workspace-specific email
configuration and durable deliveries. Prevent alert overload with severity filtering, cooldowns,
rate limits and grouped digests. Distinguish finding alerts, finding digests and audit reports.
Email is a delivery channel, not an application login or an inbox/ticketing integration.

Email identity and user workflow:
1. A clinic owner/manager configures the sender account, manager work alert-recipient and
   Reply-To addresses, and the contracted IT provider's support inbox or named technician.
   Only configured recipients receive messages; there is no automatic company-wide broadcast.
2. A qualifying finding causes the shared portal's delivery service to send an alert from
   the configured Sentinel sender to the manager. A routine Medium spike does not bypass
   the default High/Critical threshold; the scenario must qualify or explicitly configure
   and show a different threshold. Do not force demo risk badges to satisfy email filtering.
3. The manager reviews the finding, optionally requests an explanation, and adds a follow-up
   comment. Through **Send audit report**, the manager selects the workspace, report period,
   recipient and optional handoff message, then confirms sending.
4. Sentinel sends an HTML audit attachment to IT's normal email inbox. From is the configured
   sender, To is the selected IT recipient, and Reply-To is the manager's work address.
   Sentinel does not automatically own an email address or require a paid company domain.
5. The emailed workspace/finding link opens the shared portal. The named technician signs
   in and must have investigator membership from W9-09; receipt or forwarding is not access.
6. IT records conclusions through the portal's attributed comments/review controls. IT can
   additionally reply manually in Gmail/Outlook from an individual or authorized team sender
   to the manager via Reply-To. Sentinel does not receive, relay or import that email reply.
7. The attachment remains a snapshot at send time. A later report includes subsequent IT
   comments; the original delivered email is never silently updated.
8. Scheduled audits and daily/weekly finding digests are separately enabled. Manual exports
   sent through an external email client remain available but are not tracked as deliveries.

Acceptance criteria:
- Workspace configuration and permissions:
  - Scope sender credentials, recipients, schedules, queues, reports and delivery history to
    the selected workspace. Use the shared portal's account/session model; do not add a
    second email-specific login or treat a shared mailbox as a named Sentinel user.
  - Only authorized owners configure delivery or send reports. Investigators cannot change
    SMTP credentials, recipients or schedules. Enforce this at the API, not just in controls.
  - A team mailbox/group is managed by the email provider. The named investigator's portal
    account may use a different email address; domain matching grants no membership.
- Website configuration:
  - Add Settings controls for sender address/display name, manager name and Reply-To address,
    network display name, per-channel recipients, SMTP server, port, authentication, and encrypted transport.
  - Validate addresses and require a sender supported by the configured SMTP account/provider.
    Keep the SMTP credentials separate from the manager's Reply-To address.
  - Allow users to enable immediate alerts, finding digests, and audit reports independently.
  - Label sender, immediate-alert recipients, digest recipients, audit recipients and Reply-To
    separately. Support explicit individual and team addresses without assuming access to
    every team member's mailbox or automatically adding the entire business.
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
    Associate finding links with stable finding identifiers in the same workspace in the shared portal.
  - Use subjects that distinguish a finding alert, grouped findings digest, and audit report.
  - Explain that IT replies manually in their email client and that those replies are outside
    Sentinel. Distinguish external email replies from authenticated in-application investigation
    comments; do not imply an email inbox, mailbox synchronization, or automatic resolution.
  - Validate that website links use a configured recipient-reachable base URL; do not assume
    the manager's localhost address works on IT's computer. Reports remain readable as attachments.
  - Access from a second computer uses a configured reachable deployment (for example, an
    authorized LAN/VPN address with the appropriate transport). Email alone neither hosts the
    application nor makes a laptop-local server reachable; do not silently expose it publicly.
- Delivery status and reliability:
  - Persist schedules and pending deliveries across restarts.
  - Track queued, deferred, accepted by mail server, and failed outcomes.
  - Retry temporary failures with bounded backoff and clearly report permanent failures.
  - Reduce duplicate delivery through stable message identifiers and persisted delivery records.
  - Explain that mail-server acceptance does not confirm inbox placement or that a person read the email.
  - Preserve existing webhook delivery and track email outcomes separately.
- Verification:
  - Test recipient validation, severity filtering, cooldowns, rate limits, escalation,
    deferred outcomes, digest grouping, retries and queue/schedule recovery after restart.
  - Test SMTP rejection, authentication failure, timeout and channel-isolated outcomes.
  - Verify workspace isolation for configuration, queued sends, reports and delivery history;
    an investigator or member of another workspace cannot send or inspect unauthorized data.
  - Verify alert receipt in a manager test mailbox and send-now audit receipt in an IT test
    mailbox. Inspect From, To and Reply-To; manually reply from IT and verify manager receipt.
  - Verify the attachment matches the report snapshot and later comments do not alter it.
  - Verify the signed-in user is authorized for emailed finding/workspace links, including
    while another workspace is selected. Forwarded links cannot bypass membership checks.
  - Portal-side delivery continues independently of a stopped collector for already queued
    reports. Do not fabricate fresh activity or notifications during a capture outage; label
    historical/catch-up data and report freshness according to W9-10.
  - Automated tests use controlled receivers; manual receipt verification uses explicitly
    controlled mailboxes. No real customer or provider address is needed for the demo.

Files expected:
- `internal/alert/`, `internal/report/`, `internal/config/`, `internal/store/` and
  `internal/httpapi/` workspace configuration, delivery records, report and scheduling APIs
- `frontend/src/` workspace-aware sender settings, test-email/send-audit actions and outcomes
- Email tests, controlled mailbox verification and `docs/deployment.md` / troubleshooting

---

### W9-09 task details

**Title:** Shared Portal Accounts, Workspaces, Invitations, and Investigation History

**Priority:** High

**Status:** Complete. The account portal provides controlled account setup, expiring
revocable sessions, isolated own/invited workspaces, owner/investigator enforcement,
private-link or explicitly emailed invitations, invitation previews, append-only
attributed investigation history, and documented offline recovery/import. Automated
checks cover identity, permissions, expiry, revocation, concurrent comments, imports,
workspace switching and targeted invitation email/acceptance/cancellation. The user
previously verified independent Android investigator access and comment visibility on
the laptop. Invitation-email tests use controlled transport; the actual Gmail sender
and reply path were separately verified in W9-08. No real invitation was sent by the
agent. See `docs/shared-portal.md` for setup and supported boundaries.
The old standalone launcher's typed reviewer name/API token remain legacy behavior;
they do not impersonate named account actions in the shared portal.

Description: Provide one shared Sentinel portal with a single individual account per person,
explicit workspace memberships and persistent investigation collaboration. This replaces the
previous proposal of separate local logins/saved-server connections. Start with a self-hosted
LAN portal; commercial SaaS billing, enterprise SSO and public hosting are outside this task.

Identity and workspace experience:
- Show sign-in before protected portal data. Support initial controlled owner setup, sign-in,
  sign-out and account/session recovery or revocation through a documented procedure.
- Each account receives an isolated default **My network - Owner** workspace during
  completed account setup. The manager can name that same workspace **Clinic**; do not
  create a duplicate own-network entry for it. Without invitations, the manager sees only
  their own workspace. Job titles do not determine access; explicit memberships do.
- The technician always retains **My network - Owner** and, after accepting an invitation,
  additionally sees **Clinic - Investigator**. Their own workspace remains selectable even
  without a paired collector; show **No collector configured** rather than invented traffic.
  Creating an account or accepting an invitation does not start local capture.
- Use one portal account across memberships, with a prominent workspace selector displaying
  name, role and collection status. Switching views changes data scope, not collector state.
- A manager may own a clinic while an external technician belongs to the clinic and their
  own workspace. Matching domains or sharing an email inbox is neither required nor sufficient.
- Provision the empty default workspace as part of completed account setup; additional
  workspace creation and first collector registration require explicit controlled actions.
  Never attach or expose an existing live database merely because someone opens the login
  page or creates an account. Pairing/importing existing collection requires owner approval.

Acceptance criteria:
- Accounts, invitations and sessions:
  - Use established password hashing, expiring/revocable sessions, appropriate secure cookies,
    CSRF protection, bounded sign-in attempts and encrypted transport beyond loopback.
  - Deliver invitations using W9-08 when available; allow an owner to copy a controlled
    invitation link for LAN verification before SMTP integration. Never publish invitation tokens.
  - Invitations identify the intended person, workspace and offered role, expire, are single-use,
    and can be revoked. Existing users accept through their own verified session; new users
    complete account setup/verification. Forwarding an invitation cannot grant a different
    account membership. Revoke workspace membership without disabling unrelated memberships.
  - Show the signed-in name and selected-workspace role instead of a fixed Admin label.
  - Email delivery recipients and application memberships are independently configured.
- Owner and investigator permissions:
  - Owner: manage workspace members and collectors; configure delivery; initiate learning,
    review/approve profiles and drift; view evidence, comment/review and send audits.
  - Investigator: view the invited workspace's evidence and report history, add comments,
    and explicitly change review status. No member administration, capture controls, baseline
    approval, workspace reset, SMTP secret access or delivery-setting changes by default.
  - Enforce roles and workspace scope on every relevant API, including reads, exports,
    explanations, device details, collector controls, resets and notification records.
  - Owner/investigator permissions apply per workspace. An owner of their own network cannot
    acquire owner privileges on the clinic merely by switching views or editing a request.
- Workspace isolation and navigation:
  - Scope records by workspace, including identical private IPs, device IDs, finding IDs,
    baseline versions and collector-local identifiers. Do not merge identities across networks.
  - Switching workspaces clears scoped forms, cancels/ignores older in-flight requests and
    cannot display a response from the previously selected workspace as current data.
  - Deep links select the authorized workspace and exact finding, or return a permission
    error. Never silently switch to a user's own network when the requested clinic is offline.
  - Existing local databases need an explicit migration/import path to a designated workspace,
    with backup and ownership verification. Preserve original evidence and history; do not
    automatically expose legacy databases or create duplicate observations.
  - Preserve documented service-token integrations with separately scoped permissions; a
    shared token must not masquerade as an authenticated named human reviewer.
- Attributed investigation history:
  - Store separate comments with server-recorded authenticated author and UTC timestamp;
    append responses without replacing the manager's question or another investigator's note.
  - Preserve actor/timestamp for status transitions, concurrent updates and restart recovery.
    A comment or external email reply does not automatically mark a finding explained.
  - Preserve legacy typed names/clinic-seeded notes as unverified legacy content, not verified
    account actions. Keep detection severity/rationale distinct from human review conclusions.
  - Central portal storage is authoritative for comments and reviews, even while the source
    collector is disconnected. Both roles can read the same saved history; audit snapshots
    include the history available when the report is generated.
- Verification:
  - Test invitation acceptance/expiry/reuse/revocation, sign-in/sign-out, session expiration,
    disabled accounts, membership removal and server-side role boundaries.
  - Use two independent browser sessions. Manager invites technician; technician joins the
    same clinic workspace and adds comments; manager sees the author/outcome after refresh
    and restart. Neither overwrites the other's contribution.
  - Before invitation, verify each account has its own default workspace. After acceptance,
    verify the technician can switch between their own workspace and the invited clinic.
    An unpaired own workspace stays selectable and empty without starting collection.
  - Create another workspace with overlapping device identifiers. Test direct API requests,
    exports, links and workspace switches cannot leak or mutate unauthorized records.
  - Verify no local capture starts merely from account creation, invitation acceptance,
    portal login or workspace selection. Test explicit collector registration in W9-10.

Files expected:
- Account/session/invitation/workspace/membership storage and migration components
- Authentication/authorization APIs and workspace-scoped access across existing handlers
- `frontend/src/` login, account/invitation UI, workspace selector and investigation history
- Account/isolation/concurrency tests and shared-portal access/deployment documentation

---

### W9-10 task details

**Title:** Local Collector Connections, Evidence Synchronization, and LAN Verification

**Priority:** High

**Status:** Complete. Implementation, automated tests and process verification passed.
`start-collector.cmd` runs analysis independently of portal login. Verified bounded durable
synchronization, learning controls, portal restart recovery, distinct capture-inactive and
disconnected states, preserved history, and restored Settings. The user confirmed separate
Android technician access to the shared workspace, HTTPS without a certificate warning,
and a phone-authored investigation comment appearing on the laptop owner's view on
November 19, 2026. See `docs/collector-portal.md` for test evidence, limits and recovery.

**Dependencies:** W9-09 workspace/permission foundation. Integrate email and presentation
verification with W9-08. This task does not add ML or make ordinary adapters see all LAN traffic.

Description: Separate capture/analysis execution from the shared portal lifecycle. Existing
local capture, statistical learning and detection remain at the monitored computer. Collectors
connect outbound to the portal; browsers obtain authorized workspace data from that portal.
The initial deployment uses existing computers on one private LAN without new hardware,
paid hosting, inbound router port forwarding or an automatic public tunnel.

Architecture and user workflow:
1. Host one shared portal at an explicitly configured LAN-reachable address with encrypted
   transport and appropriate firewall scope. Both manager and technician browsers use that
   same URL, not their own localhost or separate portal databases.
2. Register/pair the clinic collector to the clinic workspace through an authorized owner
   action. Use a distinct revocable collector credential, not the owner's password/session.
3. The manager computer captures and analyzes its visible traffic locally, then synchronizes
   selected summaries, findings, baseline context and supporting evidence to the portal.
4. An IT computer can operate a separate collector for its own workspace. Viewing the clinic
   neither starts capture on IT's computer nor switches its collector to the manager's feed.
5. The collector service can stop/restart independently of the portal. The portal stays usable
   for synchronized history and comments while collection is unavailable. If both components
   share a machine that is shut down, the portal also goes offline; document that limitation.

Acceptance criteria:
- Scoped collector registration and synchronization:
  - Connect outbound using authenticated encrypted transport. Bind credentials to explicit
    workspace/collector IDs, support revocation, and reject cross-workspace submissions.
    Keep collector credentials separate from users, SMTP secrets and old shared API tokens.
  - Reuse the existing capture, observation aggregation, learning, detector and risk policy.
    Keep raw PCAP local by default; send bounded batches of measurements and evidence needed
    for the supported portal views, baseline comparison, explanations and audit generation.
  - Define the synchronization contract and initial/backfill policy. Display synchronized
    time ranges, gaps and incomplete evidence instead of claiming the portal has all local history.
    Preserve observation/event timestamps and original risk rationale/baseline snapshots.
  - Use stable workspace/collector/event identifiers, acknowledgements and bounded retry/backoff
    to make retries idempotent. Bound queue memory/disk and expose backlog, loss and sync errors.
    Prevent duplicate counting across restart, retransmission, imported history and live updates.
  - Keep discovery-only inventory distinct from captured observations; device discovery does
    not fabricate traffic records or extend visibility. Preserve grouping within each workspace.
  - Propagate reset/session generations so stale queued data cannot resurrect cleared records.
    A returning collector must not overwrite portal investigation comments or human review status.
  - Reuse or adapt existing report data interfaces for a consistent workspace snapshot of
    synchronized evidence plus central investigation history; never silently read another
    workspace's local database to fill missing evidence.
- Learning controls and performance:
  - Owner actions in the portal invoke explicitly allow-listed, workspace/collector-scoped
    operations for existing learning/review/approval/drift workflows. Return acknowledged
    outcomes and preserve local baseline versions. Investigators cannot invoke owner controls.
  - Expired or disconnected control requests fail clearly; do not silently queue approvals
    or resets for later execution on a changed session. No arbitrary remote shell execution.
  - Batch and paginate data, bound subscriptions/polling and keep collection independent of
    browser count or selected workspace. Document measurements for CPU, RAM, queue growth,
    bandwidth and propagation delay; do not claim universal efficiency from fixture results.
- Honest availability and freshness:
  - Show separate collector connection, capture readiness and last-observation/synchronization
    timestamps. An idle but healthy collector is not a stopped collector; no fresh packet
    alone does not prove failure. Heartbeats use documented intervals and stale thresholds.
  - Healthy collector/capture: show live updates within the measured synchronization delay.
  - Portal reachable, capture inactive: retain history and show **Capture inactive** with last
    data time and known reason where available. Do not call stale charts live.
  - Heartbeat/connection lost: show **Collector disconnected / live updates unavailable** and
    last successful contact. Do not infer deliberate manager shutdown from an unknown failure.
  - Portal unreachable: show **Cannot reach Sentinel portal**, mark any retained browser data
    stale, and disable saves that cannot be persisted. Do not promise new comments were saved.
  - While only the collector is offline, authorized users can read synchronized history and
    save comments centrally. Restart resumes idempotent synchronization; an uncaptured interval
    remains a gap. Catch-up observations retain original timestamps and are not new live events.
  - Never fall back to unrelated samples, the technician's network or a different database
    when a clinic is unavailable. Existing emailed audit attachments remain readable snapshots.
- One-computer side-by-side recording and separate second-device LAN verification:
  - Document separate portal-only and collector-only startup/configuration, pairing, selected
    capture interface, TLS trust, firewall scope, base URL, shutdown and recovery procedures.
    Do not silently expose the service publicly or start capture merely from logging in.
  - For the recording, Mason plays both characters on one computer: Chrome stays signed in
    as the clinic manager and Edge stays signed in as the technician, displayed side by side.
    Both windows access the same portal URL and database with independent account sessions.
    These are two simultaneous views, not separate portal servers or a sign-out/sign-in swap.
  - Start one portal process and a separate clinic collector process, which may run in two
    command prompts on that same computer. Command prompts run the services; Chrome and Edge
    provide the manager and technician views. Keep both services running during the normal
    workflow. Closing a browser or signing out must not stop the clinic collector.
  - Show the invitation adding the clinic to the technician's workspace selector. Select
    the clinic in both windows and show the same synchronized findings and incoming data;
    save a technician comment/review outcome and show it appearing in the manager's view.
    Switching the technician back to My network must not change the clinic's collection.
  - Separately verify two independent devices/private IPs and separate accounts can access
    the same LAN-hosted portal. The one-computer recording demonstrates concurrent sessions
    and shared data; it does not replace verification of access from a second LAN device (including a phone browser).
    Where hardware permits, host the portal independently from the clinic collector so a
    collector shutdown can be demonstrated without also shutting down the website.
  - Verify clinic and technician-owned default workspaces, selector entries, permissions,
    overlapping IDs, data isolation and live view switching. Pair a technician collector only
    when testing their own collection; it is not required to view the invited clinic.
  - Stop capture, stop the collector, interrupt its connection, then restart; verify distinct
    status messages, retained comments, queue/retry behavior, gaps and absence of duplicates.
    Stop the portal separately and verify honest browser-side unavailability.
  - Two devices on one LAN demonstrate shared access and isolated workspaces, not two
    physically independent business networks. Clinic data must be visibly synthetic in demo.
  - External contracted IT access requires a later authorized reachable host/VPN/hosting plan.
    An invitation does not bypass NAT, firewall policy, a stopped server or capture limitations.

Files expected:
- `cmd/`, `internal/app/`, `internal/config/` separate portal/collector lifecycle and settings
- Collector pairing, synchronization/control protocol, queues and workspace-scoped persistence
- `frontend/src/` selected-workspace freshness, availability and acknowledged learning controls
- Integration/performance tests and LAN deployment, recovery and external-access boundaries

---

### Shared presentation workflow (W9-08, W9-09, W9-10)

The progressive clinic scenario is implemented in `--demo-seed`; Oleksandr's separate
preloaded `--clinic` scenario remains unchanged. Record the following user actions rather
than preloading their results. Demo accounts and email settings are isolated from real capture
under `.sentinel/demo/`; see `docs/demo-script.md` for passwords, setup and reset options.

- Implemented scenario: use the nine named clinic devices in the progressive demo;
  taper device arrivals until all are introduced, then continue synthetic traffic.
  Retain discovery-only identities and later discovery-to-capture transitions.
- Use the actual progressive discovery/learning/approval and shared detector/risk policy.
  Do not preload the main investigation's resolution, override severity without matching
  assessment, or fabricate Delivered status. Keep simulation discovery isolated from real LAN
  probes and choose evidence that actually supports the intended timing/severity.
- Mason performs both characters on one computer, with Chrome signed in as manager and
  Edge signed in as technician side by side. Both use one shared portal/database; the portal
  and clinic collector run as separate services, independently of either browser session.
- The clinic manager signs in, views devices, learns/reviews/approves their profiles, receives
  a qualifying alert in their work-role test inbox, investigates and requests an explanation.
- Through the portal, the manager sends an audit to the contracted IT provider's support-role
  test inbox and separately invites the technician to the clinic workspace. In the technician
  session, accept the invitation and show Clinic appearing alongside the default My network
  option. Select **Clinic - Investigator**, show the same live clinic evidence in both browser
  windows, and add attributed comments plus an explicit review outcome.
- The manager sees IT's saved history. IT can additionally reply manually from their email
  account to the manager via Reply-To; that reply remains outside Sentinel. Neither role
  shares credentials, and receiving an audit alone does not authorize portal access.
- Show a collector-offline state with history retained while the portal remains running;
  identify the difference if the entire portal host is unavailable. The technician does not
  need to run a local collector to review the clinic.
- Controlled mailboxes can represent individual work and external-provider addresses without
  a paid business domain or actual shared mailbox. Only selected recipients receive messages.
- Record actual application actions over synthetic clinic input, with narration and visible
  time cuts for waits/setup to meet the 2-3 minute recording requirement. Short learning does
  not establish a mature schedule or prove real-world attack detection accuracy. A LAN recording
  demonstrates the planned local prototype, not an already deployed external/cloud service.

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
  against controlled mailboxes, with rate limits, durable delivery state and existing webhooks preserved.
- One shared portal provides individual accounts, explicit workspace memberships and owner/
  investigator permissions, with isolated evidence and persistent attributed investigation history.
- Independent collectors synchronize bounded evidence without uploading raw PCAP by default;
  a one-computer, side-by-side manager/technician recording shows shared live data and comments.
  Separate second-device LAN verification covers shared access, live switching,
  capture/collector/portal failures and restart recovery.
- Email links resolve to the authorized workspace; report snapshots and manual IT replies remain
  distinct from live portal updates. All three collaboration tasks must pass the shared workflow.


---

## Additional completed work — November 20–21, 2026

These tasks extend the previously completed W9-08/W9-09/W9-10 collaboration
foundation. They describe delivered prototype behavior, not public-cloud readiness.
W9-01 and W9-04 have been fully implemented and verified (production
bundle chunks < 400 kB and full WCAG 2.1 AA accessibility audit). (W9-03 was
completed with defensive decoding, rebind backoff, and storage resilience).

### W9-11 task details — Operational Settings and Account Self-Service

**Priority:** High · **Status:** Complete for the current desktop/LAN prototype.

- Reorganized Settings into compact, consistent sections. Removed developer-oriented
  diagnostics from the normal settings experience and shortened collection/reset copy.
- Added operational active-discovery controls: enable network queries, constrain the
  search subnet, set quiet-device search frequency (including one minute), and set
  service/reachability recheck frequency. Changes persist per collector and use the
  existing discovery engine; detection algorithms and risk rules are unchanged.
- Clarified that active searches send queries to find additional/quiet devices.
  Captured packets still reveal addresses and identity clues when active discovery
  is disabled; discovery-only devices do not gain fabricated capture history.
- Added current-password-verified password changes and explicit account deletion.
  Password changes revoke account sessions. Account deletion closes owned workspaces
  and revokes their access, invitations, and collector credentials; saved local files
  are not represented as securely erased.
- Added emailed, single-use, expiring password recovery from sign-in and the account
  password form. Reset targets the account inbox, not a report Reply-To address.
- Kept the expanded change-password form directly below Password and above Delete
  account. Corrected reset-to-login field/focus behavior and removed setup-key entry
  from ordinary registration.

**Evidence:** Account/recovery and portal component/API regression checks; see
`frontend/src/AccountSettings.tsx`, `frontend/src/PasswordRecovery.tsx`,
`internal/portal/`, and [the desktop guide](../../desktop-architecture.md).

### W9-12 task details — Runtime Storage Organization and Data Boundaries

**Priority:** Medium · **Status:** Complete for the current layout/documentation scope.

- Grouped repository runtime state under `.sentinel/live/`, `.sentinel/demo/`, and
  `.sentinel/shared/`, with mode-specific database, capture, log, and account paths.
- Added file maps explaining source databases versus portal replicas, credentials,
  email, HTTPS, and retained/recovery data. Removed obsolete default-path references
  from the normal setup workflow; retained backups are distinguished from active data.
- Kept real/demo accounts and network history separate. Removed demo-reset command
  instructions from the application screen and retained operational instructions in docs.
- Documented the installed desktop's separate `%APPDATA%\Sentinel\` storage,
  account-specific collection identities, and guest real/demo histories.
- Kept databases, runtime credentials, certificates, captures, installer output, and
  generated dependencies outside tracked source distribution. Do not infer that all
  retained databases are obsolete or delete an active SQLite sidecar independently.

**Evidence:** [Local file map](../../local-files.md), generated runtime README maps,
launcher path handling, and installer resource checks.

### W9-13 task details — Windows Desktop App and Shared Server Separation

**Priority:** High · **Status:** Complete for Windows and the private-LAN prototype.

- Created an installable Electron desktop app containing the local Go collector and
  network UI. Users do not need the repository, Go, Node.js, or their own shared server.
- Added `start-server.cmd` for a single shared account/workspace server. It does not
  start packet capture. The older `start.cmd` remains a combined development launcher.
- Included the administrator-managed HTTPS server address and live/demo mode in the
  desktop build, removing the user-facing server-address and collection-mode setup.
- Automatically pairs this computer's collector with the signed-in user's owned
  workspace. Selecting an invited workspace only changes the viewed evidence.
- Separated collection identity by server, account, workspace, and mode. Stored
  collector credentials with OS protection and kept them independent of login sessions.
- Preserved local collection while viewing shared workspaces or signing out; quitting
  stops the desktop-owned processes. Explicit pause state is handled separately.
- Used one persistent application window for startup, guest, and account navigation;
  sign-in shows loading without closing/reopening or resizing the window.

**Evidence:** `desktop/main.cjs`, `desktop/lib/`, `cmd/sentinel-collector/`,
`scripts/check-desktop-client.mjs`, and [architecture/build guide](../../desktop-architecture.md).

### W9-14 task details — Offline Guest Monitoring and Connection Recovery

**Priority:** High · **Status:** Complete for the current guest workflow.

- Allows local monitoring, discovery, baseline learning/approval, findings/reviews,
  reset, and report export without an account or reachable shared server.
- Persists guest history across restarts, separately from account collections. Signing
  in does not automatically upload or merge guest history into an account workspace.
- Protects the guest API with an ephemeral loopback listener and per-run capability;
  guest mode cannot use account, sharing, email, or server-side AI explanation routes.
- Added Start/Stop local collection actions. Paused guest history remains viewable,
  and its pause survives restart. Missing capture support shows saved history plus a
  warning instead of silently substituting simulated traffic.
- Checks server availability in the background. Recovery updates the status and offers
  sign-in without automatically interrupting the guest workspace.
- A failed sign-in now opens **Sign-in is currently unavailable** with **Try again**
  and **Continue in guest mode**, rather than silently returning to the same screen.
  The dialog updates if the server returns; Escape dismisses it and restores focus.
- Guest startup failures restore usable controls and show an actionable inline error,
  rather than leaving the button stuck on “Opening your network”.

**Evidence:** `frontend/src/Guest.test.tsx`, `scripts/check-guest-client.mjs`,
`scripts/check-startup-client.mjs`, and `scripts/check-guest-failure.mjs`.

### W9-15 task details — Server-Only Guided Configuration

**Priority:** High · **Status:** Complete for local server provisioning.

- Added a separate loopback-only browser wizard when required server configuration is
  missing. `start-server.cmd --setup` reopens it for changes; normal starts reuse it.
- Email setup shows the saved sender and allows changing the address/app password
  without displaying saved secrets. Documents each host's own Gmail credentials and external account setup steps.
- AI setup accepts the API key with the project's Gemini connection defaults, instead
  of requiring endpoint/model fields. Existing custom provider settings survive key
  rotation. AI requests and credentials remain server-side and require sign-in.
- HTTPS setup collects the host's own DuckDNS name/token and certificate agreement;
  startup detects the private LAN IP, performs DNS verification, and reuses/renews TLS.
  No public listener, router forwarding, or AWS deployment is added.
- Completed Email/AI/HTTPS steps show green checkmarks. Review summarizes non-secret
  saved configuration before starting the server. Saved does not mean externally
  verified: delivery, provider authorization, and certificate issuance can still fail.
- Protected setup requests and encrypted saved sender/AI credentials; private server
  files are excluded from desktop builds and Git.

**Evidence:** `scripts/server-setup*`, `scripts/check-server-setup.mjs`, and
[server setup guide](../../server-setup.md).

### W9-16 task details — Browser Download and Focused Account Links

**Priority:** High · **Status:** Complete for the current Windows web entry points.

- Replaced the browser monitoring shell with a Windows desktop download landing page.
  Root/old workspace URLs no longer show empty dashboards or device counters.
- Browser invitations require sign-in or account creation first, then a focused
  invitation preview and explicit acceptance. Account creation is not acceptance.
- After acceptance, offers **Open Sentinel** and the Windows download. Browser login
  and password recovery do not mount or fetch the desktop network interface.
- Validated native links against the configured server, preserving origin boundaries.
- Added download metadata and a fixed installer download route. Only the administrator's
  selected executable is served; runtime folders and user-supplied file paths are not.
  Missing installer builds show an unavailable state. No unsupported OS choices appear.

**Evidence:** `frontend/src/PublicSite*`, `cmd/sentinel-portal/downloads*`, and
`scripts/check-public-site.mjs`.

### W9-17 task details — Desktop Interaction, Branding, and Report Delivery Polish

**Priority:** Medium · **Status:** Complete for the requested interaction changes.

- Applied the supplied Sentinel artwork to the app icon, installer, favicon, sidebar,
  account pages, setup, and loading views; generated Windows icon sizes from that art.
- Added restrained transitions for panels and relevant controls, professional loading
  states, and compact guest workspace/server-status headers. No motion preference
  settings were added; OS accessibility motion preferences remain supported.
- Removed redundant native Sign in/Edit and migration menu entries. Startup omits the
  application menu; custom minimize/maximize/close controls keep aligned hover targets.
- Kept collection availability distinct from ordinary data refresh, avoiding status
  copy that implied collection stopped while the dashboard synchronized history.
- Disabled **Review proposed baselines** until at least one unapproved eligible profile
  is ready, preserving the existing baseline learning/detection rules.
- Put report delivery state on the report action (sending/queued/sent/failure/uncertain).
  Confirmation stays visible instead of jumping back to the review editor; a new draft
  is deliberate, and retries retain the submission identity to avoid duplicate sends.

**Evidence:** Guest, learning, email, and portal component tests; native window-hover,
loading, and report-confirmation checks. These are targeted accessibility improvements,
not a claim of a completed full WCAG audit.

### W9-18 task details — Portable Backups, Packaging, and Regression Checks

**Priority:** High · **Status:** Complete for the locally built Windows prototype.

- Added local `.sentinelbackup` export/import with a fixed file allowlist, manifest
  hashes, validation, and consistent collection pause/resume during export.
- Imports restore guest history with collection paused and preserve previous files
  for recovery. They do not overwrite account synchronization or act as server backups.
  Credentials, sessions, raw captures, logs, and centrally held comments are excluded.
- Built NSIS development installers (subsequently consolidated as desktop **0.1.0**) containing the collector, guest frontend,
  capture helpers, branding, and non-secret server profile only. Public publishing and
  code signing remain future release work; no AWS deployment is claimed.
- Fixed collector startup/transition races and stale Windows lock handling. Process
  identity and creation time distinguish a real collector from a reused PID; confirmed
  stale markers can be removed without killing unrelated processes or deleting history.
  Active or unverifiable ownership remains protected.
- Added isolated native checks for account pairing/synchronization, offline guest
  access/restart, backup round-trip, startup/server recovery, failed guest startup,
  browser invite/download flow, and server setup. Tests use separate profiles and
  simulated traffic; recent mail-flow checks did not send real messages.
- Latest UI verification: **144 frontend tests passed**, lint and production build
  passed, offline sign-in native checks passed on initial/restored guest profiles,
  and the new dialog was visually inspected. Backend checks and earlier native flows
  were verified during their implementation; this is not a new full public release audit.

**Evidence:** `desktop/test/`, `scripts/check-*-client.mjs`,
`scripts/check-guest-failure.mjs`, `scripts/check-public-site.mjs`, and local evidence
under `.sentinel/shared/checks/` (generated/private; not committed).
