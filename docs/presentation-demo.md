# Sentinel presentation and demo script (W7-07)

Target: 10 minutes plus questions. Use [the synthesis](project-synthesis.md) for
results and limitations; use [the command guide](demo.md) for setup details.

## Fast deterministic alternative (W8-03)

Run `.\start.cmd --demo-seed` for a prepared offline walkthrough with all four
findings immediately available at http://127.0.0.1:8080/. Follow
[the isolated demo guide](demo-script.md). Clearly identify it as synthetic; use
this instead of the live launch/learning steps below when time or Wi-Fi is limited.
It uses the real detector with authored profiles, simulated notification outcomes,
local explanation fallback and no live collector. Do not present it as field data.

## Before presenting

1. Install the documented Go/Node/Wireshark/Npcap dependencies. For Docker checks,
   confirm Docker Desktop is running. Do not repair/reinstall Windows during a demo.
2. Use a network you have permission to observe. Close sensitive traffic and avoid
   displaying API keys, webhook addresses, raw PCAPs or analyst notes publicly.
3. Prepare an approved demo baseline on the presenting computer. Allow at least
   two minutes for Demo learning and longer for quiet devices. Do not present demo
   training as representative production history. Do not reset your working DB.
4. Run the evidence command below beforehand. Keep its reports available offline.
   The benchmark is synthetic, so it remains usable when Wi-Fi is unavailable.
5. If showing AI, configure the existing provider instructions in `demo.md` before
   starting. Otherwise demonstrate the honestly labeled local template.

## 0:00–1:00 — problem and objective

Say: “A traffic total alone does not tell us whether a device changed behavior.
Sentinel compares recorded activity with an approved historical profile and gives
an operator evidence to review. We tested four controlled deviations, and we keep
that experiment separate from claims about real attacks.”

Show the architecture verbally or on a slide:

```text
Visible adapter traffic -> collector -> SQLite observations
                                   -> covered-window learning -> reviewed baseline
New covered windows + approved baseline -> findings -> review / optional AI
Historical records -> audit exports / optional scheduled digest
```

## 1:00–2:00 — launch and visibility

In the repository root, use one terminal:

```powershell
.\start.cmd
```

Expected: selected adapter, `.sentinel/live.db`, service startup, website opens.
Keep that terminal running. If a port is occupied, stop the earlier launcher first;
do not kill arbitrary processes.

Show Dashboard, Live API and Refresh. Generate traffic **on this computer** by
browsing a new site or downloading a small file. Say: “This capture sees traffic
visible here. Seeing another device's broadcasts does not mean we captured its
Internet downloads.” Do not promise whole-network coverage from client Wi-Fi.

## 2:00–3:30 — inventory and learning

Show Devices: categories, a known advertised name, related IPv4/IPv6 addresses and
identity evidence. Say: “Grouping uses corroborating evidence; shared proxy MACs
cannot safely merge every endpoint. Unknown means we lack sufficient evidence.”

Show Dashboard > Live baseline learning. If starting fresh, select Demo, start
learning, and explain progress while presenting the next section. Review a ready
candidate's destinations, protocols and traffic statistics, then explicitly approve
it. Expected: approved history grows and monitoring uses a fixed version.

Say: “Approval is an operator decision, not automatic trust. A short sample is
provisional. Gaps do not count as quiet traffic. Timing alerts need longer history.”
If no candidate is ready, explain the coverage/activity gate and use prepared
evidence; do not repeatedly click approval or fake capture heartbeats.

## 3:30–5:00 — findings and explanations

Show an existing finding in Alerts, open review, inspect its device, time, rule and
evidence. Add a non-sensitive test note; change review status if appropriate.
Expected: the note/status survives Refresh. “Open findings” means unresolved
recorded findings, not confirmed attacks or devices currently compromised.

Show Behavioral Analysis > Generate explanation. Expected: either an AI/provider
label or Local template. Say which actually occurred. A model explains recorded
evidence; it is not the detector or baseline learner. If provider delivery fails,
show the fallback label and continue.

Do not wait for a guaranteed live anomaly: it requires a completed covered window,
flush allowance and analysis cycle, and normal new traffic may produce no finding.

## 5:00–6:30 — controlled results and scale

Show `docs/project-synthesis.md` and its checked-in JSON evidence. Say: “Five seeds
of seven generated training days and one evaluation day each detected four injected
deviations, with zero extra findings in that dataset. The default threshold monitor
caught one, raised four false alarms and missed three. These are modeled scenarios,
not a measured real-world 100% detection rate.”

Show the threshold sensitivity table: lowering limits adds noise; raising them
misses changes. Explain the comparator and scoring limitations. Show the scaling
table, then say: “This is a five-device memory-store experiment. Some latency fields
use timer fallbacks or derived estimates; we do not claim measured microsecond
capture-to-alert response or constant-time behavior.”

## 6:30–8:00 — audit, drift and diagnostics

Export audit HTML from Dashboard using the chosen overview period. Open it and
show inventory, findings and resolution metrics. Print preview can save PDF;
there is no built-in PDF renderer. Explain that current baseline availability and
stored history constrain retrospective conclusions.

Show Baseline drift review if a proposal exists. Review full proposed evidence;
approval creates a new baseline version, dismissal leaves it unchanged. If empty,
say: “A proposal requires persistent changes across three sufficiently covered
hours. We test that with controlled timestamps rather than pretending this short
demo accumulated three hours.”

Open Settings > System Diagnostics. Show ingestion, buffer use, SQLite and delivery
state. Driver drops are not measured. Capacity rejections can be recoverable and
must not be described as confirmed lost packets. Scheduled digests require explicit
configuration; no configured receiver means no delivery demonstration.

## 8:00–9:00 — packaging and verification

Explain: “The release checks build the CLIs and website, test fixtures and isolated
storage operations, and exercise containers. ARM64 ran under emulation; physical
Pi deployment and mirror-port throughput remain unqualified.” Show the saved check
reports if available. The edge guide describes real capture placement and its
current learning limitations; Docker alone cannot expose all LAN traffic.

## 9:00–10:00 — conclusion

Say: “The contribution is an integrated, reviewable workflow connecting historical
profiles, deviation evidence and operator decisions. Controlled results support the
mechanism. Next we need labeled multi-network field data, better timing/loss
measurement and operator usability testing.”

Stop with Ctrl+C in the launcher terminal. If `cmd.exe` asks “Terminate batch job
(Y/N)?”, answer Y. Saved profiles and history remain in the live database.

## Commands to collect and verify evidence

After stopping the demo, from the repository root:

```powershell
# Fresh fixture, five-seed comparison, sensitivity and streaming evidence.
node .\scripts\collect-defense-evidence.mjs

# Detector, simulation, covered-window learning/drift and report regression tests.
go test -count=1 -timeout 5m ./internal/evaluate ./internal/detect ./internal/learning ./internal/report

# Website component tests (run separately from the release script).
npm --prefix frontend test

# Full existing release checks, including Docker.
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\check-release-week8.ps1

# Multi-platform packaging checks; ARM64 execution uses emulation on AMD64.
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\check-edge.ps1
```

Expected: evidence saved under a new `.sentinel/defense-...` directory; Go/frontend
tests pass; release and edge reports record successful required stages. A timeout
or skipped stage is not a pass. The Week 8 runner includes frontend tests and multi-platform edge packaging;
legacy Week 6 entry points forward to it. Tests use isolated stores; don't substitute
the live DB for fixture/pruning test databases.

## Questions to prepare for

**Why not label everything automatically?** Names, vendors and services are hints;
randomized/shared MACs and unavailable services limit certainty. Invented certainty
would make grouping and baselines less reliable.

**Is the baseline AI?** No. It is covered-window statistics and explicit rules.
Gemini optionally explains an already recorded finding and may fall back locally.

**Does a deviation mean malware?** No. It can be an expected update or a new service.
Review evidence and ownership before deciding how to respond.

**Does Docker prove it works on a Pi or sees the whole network?** No. Packaging,
emulation, physical performance and capture visibility are separate checks.

**Does this prove users understand changes better?** Not yet. Reviewable evidence
is implemented; a controlled human task study is still needed to test that claim.
