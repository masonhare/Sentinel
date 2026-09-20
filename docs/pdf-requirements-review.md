# PDF Requirements Review

## Scope

This review checks the Week 1 scaffold and Week 2 plan against the Project Sentinel brief in `Sentinel.pdf`. The PDF describes a controlled small-network monitoring and behavioral-analysis system that collects metadata, builds historical baselines, detects meaningful deviations, and presents evidence for user review.

## Alignment

| Requirement Area | Current Status | Follow-up |
| --- | --- | --- |
| Controlled small-network scope | Week 1 keeps the app local, simple, and fixture-driven. The SQLite persistence decision fits the PDF's controlled lab environment. | Keep external dependencies limited until the local pipeline works end to end. |
| Metadata rather than payload inspection | `core.Observation` captures device, destination, protocol, bytes, connections, and time. This covers the PDF's device, destination, traffic volume, protocol/flow, connection frequency, and time-based activity data areas at a foundation level. | Add richer device identity and source/interface metadata only when needed by collection adapters. |
| Network/device collection | `internal/collect` defines a `Collector` interface and fixture collector. This is enough for Week 1 but does not yet collect from a router, host, packet source, flow log, or ARP/device discovery source. | Week 2 should keep fixture ingestion first, then add real collection adapters after the baseline and detector contracts are stable. |
| Feature extraction | The current model stores raw normalized observation fields. There is not yet a separate feature extraction layer for activity windows, common destinations, typical volume, or connection frequency. | Add feature extraction as part of baseline construction before detector logic grows. |
| Historical database | SQLite is selected in `docs/persistence-strategy.md`, but only behavioral changes currently have an in-memory store. Observations and baselines are not persisted yet. | Implement observation and baseline store interfaces, then SQLite stores. |
| Behavioral baseline | Week 2 includes baseline snapshot modeling, building, and storage. No baseline code exists yet. | Build baseline snapshots from normal evaluation fixtures before changed-scenario detection. |
| Change/anomaly detection | `core.BehavioralChange` captures summary, evidence, risk, status, and timestamps. No detector implementation exists yet. | Start with new device, new destination, traffic volume increase, and unusual timing detection, matching the PDF's controlled change examples. |
| Evidence and risk analysis | Behavioral changes require evidence and risk levels. The store protects evidence slices from accidental mutation. | Add clear evidence mapping from detector findings to observations once persistence is added. |
| Dashboard/API path | `docs/frontend-api-contracts.md` sketches health, changes, and observations contracts. There is no HTTP API or dashboard implementation yet. | Add API/dashboard tasks after the ingestion, baseline, and detector loop is working. |
| Evaluation framework | Evaluation fixtures now cover normal behavior and controlled changes for device, volume, destination, and timing. Tests validate fixture quality. | Add measurable evaluation output for detection accuracy, false positives, false negatives, latency, and database/query performance. |
| Optional AI explanation | No AI/LLM component exists, which matches the PDF's statement that AI should not be the foundation. | Keep AI explanations as a later optional layer that explains detector-produced evidence. |
| Readiness and buildability | The app has readiness output, config defaults, tests, and CI workflow. | Keep `go build ./...` and `go test ./...` as required checks. |

## Gaps

- No real network metadata collector exists yet.
- No observation database implementation exists yet.
- No baseline snapshot model or builder exists yet.
- No change detector exists yet.
- No HTTP API or dashboard exists yet.
- Evaluation criteria are identified in the PDF, but metric calculation and reporting are not implemented yet.

## Conclusion

The Week 1 code is aligned with the PDF as a foundation: it establishes validated domain types, a collector boundary, readiness wiring, deterministic in-memory change storage, a persistence direction, and evaluation fixtures. The project is not yet an implementation of the full PDF system. The main missing pieces are the actual observation pipeline, SQLite-backed history, baseline generation, first detector, evaluation metrics, and dashboard/API layer.
