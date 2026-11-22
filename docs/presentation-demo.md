# Project Sentinel - Defense Presentation & Walkthrough Guide

Target Duration: **10 minutes presentation + 5 minutes Q&A**.  
Companion Reference: [Project Synthesis & Evaluation](project-synthesis.md) | [Demo Guide](demo.md) | [Live Simulation Script](demo-script.md).

---

## 1. Presentation Strategy & Setup

### Presenter Checklist
1. **Pre-flight Dependencies**: Confirm Go 1.22+, Node.js 20+, and Wireshark/Npcap are installed.
2. **Offline Resilience**: When internet access is uncertain or Wi-Fi policies prohibit promiscuous capture, use the **deterministic live simulation mode** (`.\start.cmd --demo-seed`). It exercises the entire production UI, discovery engine, baseline learning, anomaly detector, review triage, and report export without live network dependencies.
3. **Pre-Generated Evidence**: Ensure a fresh evidence bundle has been collected prior to the presentation:
   ```powershell
   node .\scripts\collect-defense-evidence.mjs
   ```
4. **Credential Privacy**: Never project live API keys, private webhook endpoints, or un-sanitized environment variables during the defense.

---

## 2. Exact Timed Presentation Milestones (0:00 to 10:00)

```
0:00            1:30            3:00            5:00            7:00            8:30           10:00
|---------------|---------------|---------------|---------------|---------------|---------------|
 Problem &       Turnkey Demo &  Inventory &     4 Anomalies &   Audit Reports & Edge & Metrics  Evaluator
 Architecture    Seeder Mode     Bulk Approvals  Review Triage   Drift / Diag    Packaging       Q&A
```

---

### 0:00 – 1:30 | Problem Definition & Passive Metadata Architecture

**Script**:
> *"Small networks—home offices, medical clinics, and branch outposts—face a difficult security challenge: traffic is almost entirely encrypted (TLS 1.3 / QUIC), making Deep Packet Inspection expensive, fragile, and privacy-invasive. Traditional SIEMs are too complex and noisy for non-specialist operators.*
>
> *Project Sentinel takes a different approach: **passive metadata extraction and non-parametric statistical behavioral profiling**. We do not inspect packet contents. Instead, we compute mathematical baselines of normal device behavior—median volume, 95th percentile rates, median absolute deviation, recurring activity schedules, and peer destinations. When a device deviates significantly from its historical profile, Sentinel provides an operator with clear evidence to investigate."*

**Visual**: Show the core pipeline architecture:
```text
Live Packet Stream / NetFlow UDP
       │
       ▼
StreamingBuffer (10k ceiling) ──► Stored Observations (SQLite WAL)
                                            │
                                            ▼
                           Covered-Window Statistical Baseline
                                            │
                                            ▼
                         Detector (4 Canonical Anomaly Rules)
                                            │
                                            ▼
                         Operator Review + Optional AI Summary
```

---

### 1:30 – 3:00 | Turnkey Demo & Seeder Mode

**Action**: In the repository root terminal, start the presentation demo:

```powershell
.\start.cmd --demo-seed
```

**Script**:
> *"Sentinel is designed for turnkey operation. With a single command, `.\start.cmd --demo-seed`, Sentinel starts its shared portal and a separate simulation collector, builds the website, and opens `http://127.0.0.1:8083/`. Accounts and saved evidence persist across launches.*
>
> *Notice that unlike a static mockup, this is the **production application engine running an isolated progressive timeline**. A newly connected simulation source starts empty, and profiles require operator approval. Restarting retains existing evidence. The simulation does not capture real network traffic. We clearly label the synthetic source in the global provenance banner."*

**Visual**: Show sign-in at `http://127.0.0.1:8083/`, then select the simulation workspace. On first connection, sign in on the host computer and your owned workspace connects automatically. Explain whether this is a new source or saved history.

---

### 3:00 – 5:00 | Device Inventory, Multi-Adapter Grouping & Accessible Baseline Approval

**Action**:
1. Watch the first 9 devices arrive on the dashboard within the first 6 seconds.
2. Navigate to **Devices**. Show categorized devices (workstations, mobile devices, IoT, IPP printers).
3. Toggle **Group IPv4/IPv6 addresses** and show that physical and virtual interfaces of the same host are corroboratively grouped without blindly merging uncorroborated bridge MACs.
4. Return to **Dashboard** > **Live baseline learning**. Select the **10-second learning window** (for demo), click **Start baseline learning**.
5. When candidate profiles reach **Ready for review**, click **Review proposed baselines**.
6. Use the selection toolbar to select ready profiles and click **Approve selected**.

**Script**:
> *"Within seconds, Sentinel's discovery engine identifies active endpoints. It extracts advertised hostnames, IPP printer attributes, and IEEE vendor prefixes without intrusive port scanning.*
>
> *To protect against blind trust, Sentinel enforces an **explicit operator approval workflow**. Baselines are never approved automatically: automated approval risks baselining an ongoing malware infection. Operators review candidate destinations, P95 byte rates, and active intervals, then approve profiles individually or in bulk. Once approved, the baseline is locked as a fixed version."*

---

### 5:00 – 7:00 | The 4 Canonical Anomaly Rules & Live Triage/Investigation Notes

**Action**:
1. Navigate to **Alerts**. As post-approval traffic arrives, show newly detected findings.
2. Demonstrate each of the 4 canonical anomaly types:
   - **Volume Spike**: Device transmitting at multiples of its approved P95 rate.
   - **New Destination**: Monitored device contacting an unrecognized external IP/domain.
   - **New Device**: Unprofiled endpoint appearing on the subnet.
   - **Timing Deviation**: Device active outside established historical UTC operating hours.
3. Click a finding to open the **Inspect & Review** modal:
   - Change status from `detected` to `reviewing`.
   - Enter an analyst note: `"Triage note: Verified scheduled backup destination with sysadmin."`
   - Save the note. Point out that the note and status update immediately and persist across automatic 1-second UI refreshes.
4. Under **Behavioral Analysis**, click **Generate explanation**:
   - Show the natural-language explanation.
   - Point out the **AI-GENERATED** badge with model identifier, or the **LOCAL TEMPLATE** label if offline.

**Script**:
> *"Sentinel evaluates every measurement window against four canonical behavioral rules. When an anomaly is detected, it embeds the exact observation evidence into the finding record.*
>
> *Here, an analyst can investigate, record durable triage notes, and change review status. For accelerated triage, Sentinel provides an on-demand AI explainer. Notice that the AI model is strictly decoupled: it does not perform detection or change mathematical scores; it simply translates structured network evidence into human-readable summaries. If the provider is unreachable, Sentinel falls back gracefully to a deterministic local template."*

---

### 7:00 – 8:30 | Executive HTML Audit Reports, Baseline Drift & System Diagnostics

**Action**:
1. Navigate to **Dashboard** > click **Export audit HTML**. Open the downloaded HTML file in the browser.
2. Show the opening banner qualifying the report, the device inventory table, baseline coverage summary, and the complete audit trail of detected anomalies and analyst notes.
3. Show **Print > Save as PDF** in the browser to demonstrate executive printable distribution.
4. Return to the dashboard and open **Settings** > **System Diagnostics**:
   - Point out bounded memory buffer occupancy (ceiling: 10,000 entries).
   - Show SQLite database size and table row counts.
   - Highlight that secret credentials, API tokens, and webhook destinations are strictly masked.
5. Briefly mention **Baseline Drift Review**:
   - Explain the 3-hour sustained change requirement before a replacement baseline proposal is generated, preventing knee-jerk adaptations to short bursts.

**Script**:
> *"For compliance and leadership reporting, Sentinel exports self-contained HTML audit reports with inline CSS charts and full investigation history. Operators can print them directly to PDF.*
>
> *Under System Diagnostics, operators have real-time visibility into engine health: buffer occupancy, database size, and webhook delivery status. Sensitive data—including bearer tokens, LLM keys, and webhook URLs—is strictly sanitized.*
>
> *When network behavior legitimately shifts over time, Sentinel's drift detector requires 3 consecutive covered hours of consistent change before proposing a new profile version. This guarantees that temporary traffic surges do not corrupt the baseline."*

---

### 8:30 – 10:00 | Packaging, Edge Architecture, Evaluation Metrics & Q&A Transition

**Action**: Show the evaluation benchmarks in [project-synthesis.md](project-synthesis.md):
- 5 seeds across 7 training days + 1 evaluation day: **100% TPR (4/4) with 0 false positives** under controlled scenarios.
- Contrast with naive threshold monitors which generated 4 false alarms and missed 3 subtle deviations.

**Script**:
> *"In controlled multi-day experiments across five random seeds, Sentinel's behavioral baseline correctly identified all four injected deviations with zero false alarms. A conventional fixed-threshold monitor caught only one, raised four false alarms, and missed three.*
>
> *Sentinel is fully packaged for production: we provide Windows desktop launcher scripts, systemd sandboxed service units for Linux servers, rootless Docker Compose files, and dedicated deployment templates for 64-bit Raspberry Pi edge appliances with capture supervisor heartbeats.*
>
> *We have completed all release verification stages including cross-platform builds, container test suites, and regression checks. I am now happy to take your questions."*

---

## 3. Fallback Paths & Contingency Plans

| Scenario | Symptom | Immediate Contingency Procedure |
| :--- | :--- | :--- |
| **Port Conflict** | Port 8083 reported in use | Stop the previous Sentinel launcher with Ctrl+C in its terminal, then run `.\start.cmd --demo-seed` again. Do not stop unrelated Node processes. |
| **Wi-Fi Promiscuous Block** | No packets captured in live mode | Switch immediately to seeder mode: `.\start.cmd --demo-seed`. Explain that university/corporate Wi-Fi networks frequently enforce client isolation, which seeder mode bypasses. |
| **AI Provider Timeout / No Internet** | Explanation generation takes >2s or fails | Sentinel automatically falls back to deterministic local reasoning. The UI clearly displays `LOCAL TEMPLATE` and `fallback: true`. Explain this as an intentional resilience feature. |
| **Docker Engine Not Running** | Cannot demonstrate live container | Point to the verified test report under `.sentinel/release-week8-*/release.json` and explain that Sentinel compiles to a single, zero-dependency static Go binary that runs natively without Docker. |

---

## 4. Seeder Mode Deep-Dive

Sentinel provides two seeder modes tailored for evaluation and presentations:

### 1. Progressive Live Simulation (`.\start.cmd --demo-seed`)
- **Use Case**: Live 10-minute defense walkthrough.
- **Behavior**: Uses a separate persistent simulation database through the shared portal at `http://127.0.0.1:8083/`; a new source starts empty. Devices arrive along a progressive timeline (9 endpoints in the first 6 seconds, up to 72 endpoints over 15 minutes).
- **Engine**: Executes the real discovery engine, real classifier, real learning pipeline, real multi-rule anomaly detector, and real risk assignment policy. Only the underlying packet stream is synthetic.
- **Storage**: Automatically provisions a temporary, isolated SQLite database under `.sentinel/demo-defense-*/demo.db`. User live databases are untouched.

### 2. Deterministic Benchmark CLI (`cmd/sentinel-demo-seed`)
- **Use Case**: Automated repeatable grading and batch evaluation fixtures.
- **Syntax**:
  ```powershell
  go run ./cmd/sentinel-demo-seed -database demo-reference.db -at "2026-10-12T15:00:00Z"
  ```
- **Behavior**: Generates a reproducible reference SQLite database with 9 devices and 12 canonical findings covering all four deviation rules, anchored to the specified reference timestamp.

---

## 5. Model Defense Question Answers

### Q1: Why focus on passive metadata rather than Deep Packet Inspection (DPI)?
> **Answer**: *"Over 90% of modern Internet and LAN traffic is encrypted via TLS 1.3, DoH/DoT, and QUIC. Inspecting payloads requires installing intrusive enterprise root certificates on every device (impossible on unmanaged IoT devices like smart TVs or thermostats) and introduces severe CPU overhead. Passive metadata (flow volumes, packet timing, connection frequencies, and destination endpoints) provides a lightweight, privacy-preserving behavioral fingerprint that works universally across all IP devices without breaking encryption."*

### Q2: Why require explicit operator approval instead of automatically updating baselines?
> **Answer**: *"Automated baseline learning violates the zero-trust principle. If a compromised IoT device begins exfiltrating data or beaconing to a command-and-control server during an automated learning window, an unsupervised system would learn that malicious activity as 'normal'. By presenting statistical distributions (median, P95, MAD, active intervals) and requiring human approval, Sentinel ensures that only verified benign operational periods become ground truth."*

### Q3: Is the behavioral baseline an opaque deep learning / AI model?
> **Answer**: *"No. The baseline is built using transparent, non-parametric statistical metrics: median, 95th percentile, median absolute deviation (MAD), and recurring UTC operating hour masks. This provides complete explainability: every detected deviation can be traced back to exact mathematical bounds (e.g. 'Byte volume exceeded 3x historical P95'). Large Language Models are used strictly as an optional downstream explainer to translate structured evidence into human language; they never make detection or scoring decisions."*

### Q4: Does an anomaly finding mean the device is definitely compromised or under attack?
> **Answer**: *"No, and Sentinel explicitly avoids making that claim. A behavioral anomaly indicates a significant deviation from historical norms—such as an operating system software update, a large cloud backup, or a newly configured printer. Sentinel flags anomalies as evidence for operator triage, not confirmed security incidents. This preserves analyst trust and avoids crying wolf."*

### Q5: How does Sentinel prevent alert fatigue on busy networks?
> **Answer**: *"We mitigate alert fatigue through three layers of filtering:
> 1. **Configurable Risk Thresholds**: `SENTINEL_ALERT_MIN_RISK` (default `medium`) ensures low-significance novelties do not trigger external notifications.
> 2. **Deduplication Cooldown**: Repeated occurrences of the same finding across successive detection cycles are suppressed for 1 hour (`SENTINEL_ALERT_COOLDOWN`).
> 3. **Severity Escalation Bypass**: If a finding escalates in severity (e.g. volume increases from Medium to High) or is reopened by an analyst, the cooldown is immediately bypassed to ensure urgent changes are surfaced."*

### Q6: How does Sentinel handle MAC address randomization and multi-interface devices?
> **Answer**: *"Modern operating systems randomize MAC addresses for Wi-Fi privacy. Sentinel correlates endpoints using multiple corroborating signals: DHCP Client Identifiers (Option 61), mDNS/LLMNR advertised names, and local interface routing tables. Devices sharing physical and virtual interfaces (such as Wi-Fi and Ethernet on the same host) are grouped under a single device identity while preserving individual address histories. In uncorroborated cases (such as shared bridge MACs), records are kept separate to prevent false merges."*

### Q7: Does passing Docker and ARM64 tests prove performance on a physical Raspberry Pi?
> **Answer**: *"No. We explicitly distinguish container packaging verification from physical hardware performance. Our automated tests verify that the binary cross-compiles for Linux ARM64, that SQLite initializes properly in Alpine, and that API contracts hold under QEMU emulation. However, line-rate capture on a physical Raspberry Pi depends on switch SPAN bandwidth, USB/Ethernet bus limits, and kernel buffer drops. Full hardware throughput qualification remains a separate field deployment step."*

### Q8: How does the system prevent unbounded database growth during 24/7 capture?
> **Answer**: *"Sentinel enforces automated data retention via `SENTINEL_RETENTION_DAYS` (default 30 days) and periodic pruning sweeps. Raw observations older than the retention cutoff are purged in bounded transactions using SQLite freelist page reuse. Crucially, baseline profiles, version histories, detected anomaly findings with embedded evidence, and analyst notes are permanently preserved, ensuring historical auditability without disk exhaustion."*

---

## 6. Reproducible Evidence Commands

To verify and regenerate all defense artifacts before or after the presentation:

```powershell
# 1. Complete Week 8 release verification (Go, Node, Docker)
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\check-release-week8.ps1

# 2. Multi-platform edge packaging verification (AMD64 & ARM64)
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\check-edge.ps1

# 3. Live monitoring integrity and loopback capture verification
node scripts/check-live.mjs --capture

# 4. End-to-end authenticated streaming integration test
go test -v -count=1 -timeout 45s ./internal/app -run TestEndToEndAuthenticatedStreamingWorkflow

# 5. Fresh defense presentation evidence bundle
node .\scripts\collect-defense-evidence.mjs
```
