# Project Sentinel: evaluation synthesis and defense (W7-07)

Prepared November 4, 2026 (evidence timestamps use UTC, November 5).

## Research question and supported conclusion

Can historical behavioral analysis make significant changes in a small network
easier to identify and understand than conventional network monitoring alone?
This question is reproduced from the repository's earlier evaluation documentation;
the original `Sentinel.pdf` was not available in this checkout for direct review.

**The controlled experiments support device-specific baselines as a useful way to
identify the four modeled deviations compared with the implemented static-threshold
comparator. They do not establish real-world attack detection accuracy, universal
device recognition, or improved human understanding.** No operator user study,
independent labeled field dataset or commercial-product comparison was performed.

## System delivered

Sentinel captures traffic visible to a desktop adapter, stores observations in
SQLite, and learns device-address profiles through an explicit learn/review/approve
workflow. Equal-duration covered windows support comparison; missing coverage is
excluded. Active-window median, P95 and median absolute deviation describe volume.
The volume rule requires more than three times the approved active-window P95.
Timing requires substantially longer history; demo training is provisional.

Inventory combines observed MAC/address relationships, advertised names, services
and models. IPv4/IPv6 grouping is evidence-based and deliberately conservative
around shared bridge/proxy MACs. Unknown classifications remain possible; a vendor
or hostname hint is not verified product identity. A global IPv6 address assigned
to a local interface can belong to a local device; public remote destinations are
communication evidence, not additional local inventory devices.

Findings support review status and notes, optional provider-generated explanations
with labeled local fallback, historical Markdown/JSON/HTML audits, observation
retention, and operational diagnostics. Persistent drift proposals require operator
approval and preserve baseline history. Optional digest delivery has retry state
and at-least-once delivery semantics. AMD64/ARM64 container packaging is available.
These are implementation capabilities, separate from the accuracy experiment below.

## Evidence and reproducibility

Run from the repository root with Go and Node installed:

```powershell
node .\scripts\collect-defense-evidence.mjs
```

The command builds three evaluation tools and writes a new, uniquely named
`.sentinel/defense-...` directory. It never opens the live database, resets inventory,
sends webhooks or changes router settings. Allow several minutes for compilation.
Any failed command produces `failure.json` and a nonzero exit. Successful collection
means the tools completed, not that every measured result meets a production target.

The checked-in [evidence snapshot](evidence/w7-07-summary.json) contains host details,
source SHA-256 hashes, base revision and dirty-tree provenance, fixture output,
five simulation runs, threshold sensitivity and eight streaming scenarios. Its
original full reports remain in `.sentinel/defense-2026-11-05T03-07-55.707Z-26832/`.
The snapshot records uncommitted W7 implementation work; the base revision alone
does not identify that complete working tree. Reproduce from the final committed
source and expect timings to vary.

## Detection experiment

Five simulated devices train for seven generated days; one generated day is held
out for evaluation. Seeds 42–46 vary the same traffic generator with 5% drift.
This runs in seconds: **eight generated days are not eight days of live capture**.
There are four injected findings: new device, new destination, volume spike and
unusual timing. Training and evaluation data are separate; both are designed by
the same generator and do not represent independent unseen network populations.

| Result per seed (all five seeds agreed) | Behavioral rules | Static comparator |
| --- | ---: | ---: |
| Expected deviations | 4 | 4 |
| Alerts | 4 | 5 |
| True positives | 4 | 1 |
| False positives | 0 | 4 |
| False negatives | 0 | 3 |
| Precision: TP / (TP + FP) | 1.00 | 0.20 |
| Recall: TP / (TP + FN) | 1.00 | 0.25 |
| F1: harmonic mean of precision and recall | 1.00 | 0.222 |

The independent canonical five-scenario fixture regression also returned four
expected/four detected findings, four TP, zero FP and zero FN. One scenario is
normal traffic. This verifies those rule examples, not a population accuracy rate.

The comparator alerts on more than 50 MiB or 100 connections per device/hour.
It is a basic threshold implementation, not a stand-in for all professional
monitoring tools. Threshold sensitivity at seed 42 demonstrates the tradeoff:

| Comparator thresholds (bytes / connections) | Alerts | TP | FP | FN |
| --- | ---: | ---: | ---: | ---: |
| 1 MiB / 10 | 55 | 3 | 52 | 1 |
| 50 MiB / 100 (default) | 5 | 1 | 4 | 3 |
| 200 MiB / 1,000 | 0 | 0 | 0 | 4 |

Behavioral results stayed 4 TP / 0 FP / 0 FN because changing comparator thresholds
does not change the behavioral detector. These three choices are illustrative,
not exhaustive tuning or a held-out threshold-optimization study.

Scoring details matter: behavioral findings match one-to-one on rule/device and
destination when relevant; unmatched duplicates count as FP. The multi-day scorer
flattens findings across evaluation windows, so it does not independently validate
correct alert timing. The static comparator matches device/window opportunities.
This difference limits direct comparison. The JSON's `detectionAccuracy` is
TP/(TP+FP+FN), not conventional classification accuracy with true negatives.
`deviceIdentificationAccuracy` checks synthetic IDs already supplied to the store;
it does not measure MAC grouping, hostname discovery or product classification.

## Historical scaling and latency

Seed 42 on Windows AMD64, Go 1.27.1, 16 logical CPUs:

| Generated training days | Baseline observations | Training (ms) | Mean per-device memory query (microseconds) |
| --- | ---: | ---: | ---: |
| 1 | 123 | 0.521 | 10.000* |
| 7 | 861 | 1.050 | 20.642 |
| 14 | 1,722 | 1.548 | 52.452 |
| 30 | 3,690 | 4.265 | 141.504 |

These are individual run measurements, not service-level guarantees or confidence
intervals. The larger histories test a fixed five-device workload, not large fleet
scaling. Memory-store results do not characterize SQLite query or API latency.

The harness reports average evaluation-window times of 4.166–21.679 microseconds
for this seed's scaling points. **Do not present that range as a reliable measured
detection-latency bound:** when its elapsed timer is nonpositive, the harness
substitutes 100 microseconds total (4.166 microseconds/window over 24 windows).
The query value marked * similarly substitutes 10 microseconds when nonpositive.
`baselineLookupLatencyNs` is calculated as half the window time, not independently
measured, and is excluded from conclusions. No constant-time complexity claim
follows from four small benchmark points.

Canonical fixture latency times one detector call, including feature extraction
and in-memory lookup. Multi-day timing additionally spans window processing and
finding conversion/scoring preparation. Neither includes actual capture-to-alert
delay, SQLite persistence, UI polling, AI requests or webhook delivery. In live
mode, window completion, the flush allowance, scheduler cadence and browser refresh
all affect when a user sees a finding. End-to-end latency remains unmeasured.

## Streaming capacity experiment

Fresh one-second synthetic workloads, 500 conversation pairs, 10,000 buffer-entry
limit and one-second flush interval; one run at each target per mode:

| Target records/s | Buffer reported records/s | PCAP reported packets/s |
| --- | ---: | ---: |
| 1,000 | 996 | 980 |
| 10,000 | 9,948 | 9,550 |
| 50,000 | 48,793 | 41,672 |
| 100,000 | 95,112 | 73,114 |

The buffer processes pre-generated observations; PCAP uses a generated pipe feed,
not a network card. Rates use generated input count divided by elapsed duration.
Flushed observations are aggregated conversations, not received-packet counts.
All eight runs reported zero internal capacity rejections, which does not establish
zero NIC, driver or socket packet loss. Sampled heap-in-use reached 13.16 MiB for
buffer and 45.98 MiB for PCAP; these are neither RSS ceilings nor OOM guarantees.
Some flush timers read zero and provide no useful percentile bound in this run.
One-second runs cannot establish sustained capacity or a memory-leak absence.

The archived [October throughput run](benchmark-throughput.json) also includes
NetFlow UDP. Its offered-record rate ignores UDP write errors and does not confirm
all generated records were received. Keep it as historical context rather than a
lossless delivery benchmark. The older Markdown's OOM/line-rate sizing statements
are superseded by these qualifications.

## Release evidence and outstanding validation

| Area | Evidence available | What is not established |
| --- | --- | --- |
| Rules/history/approval/reporting | Go unit/integration tests; fixture report; local release smoke | Unseen-network accuracy or human review quality |
| Website | Component tests, lint and production build | Full browser E2E and independent accessibility audit |
| Containers | AMD64 and emulated ARM64 fixture runtime, website/health/HTML export; two-architecture OCI archive | Physical Pi runtime, thermal/storage endurance, mirror-port capture rate |
| Live capture | Desktop launcher/covered-window workflow | Whole-network visibility from an ordinary client adapter |
| Drift | Three covered complete hours and explicit approval tested with generated inputs | Automatic trust in persistent traffic; measured three-hour field validation |
| Digests | Local test receiver, retry/persistence/redirect/cancellation tests | Guaranteed exactly-once delivery or a production webhook integration |

Recorded prior release artifacts: `.sentinel/release-week6-2026-11-05T02-41-36-487Z-25692/release.json`
(local checks, Docker skipped) and `.sentinel/edge-2026-11-05T02-52-06-595Z-29520/report.json`
(AMD64/emulated ARM64 container checks passed; `physicalHardwareTested: false`).
Those ignored machine-local files are not distributable evidence unless attached
to the release. Regenerate checks from the final checkout using the demo script.

Known measurement work: separate recoverable capacity rejections from packet drops
in diagnostics, independently time lookups, use longer repeated saturation tests,
record received/generated counters, add window-aware ground-truth matching and
collect independently labeled field data. Review backend diagnostic webhook URL
exposure before broader deployment; frontend masking alone is insufficient.

Next validation should use several consenting networks, inventory ground truth,
capture visibility checks and controlled labeled changes. Record precision/recall
by device category and rule, grouping errors, end-to-end latency percentiles,
throughput with actual loss counters, and operator task time. Test physical ARM64
hardware and controlled capture gaps. Linux edge file/feed modes currently lack
verified capture heartbeats for website learning; see the field guide.

## Defense statement

Sentinel demonstrates an integrated path from observable network metadata to
reviewable historical deviations. The experiment shows why a device-specific
profile can distinguish routine high volume from a smaller unexpected change.
The evidence supports that mechanism on controlled inputs; broader effectiveness
and usability remain hypotheses requiring field evaluation. The product must
describe partial visibility and uncertain identities honestly.

Use the [presentation and demonstration script](presentation-demo.md) for the
live walkthrough and expected outcomes.
