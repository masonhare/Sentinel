# Evaluation tools and metric definitions

The current defense and verified results are in [Project synthesis](project-synthesis.md),
with the [presentation script](presentation-demo.md) and
[checked-in evidence](evidence/w7-07-summary.json). This replaces earlier broad
claims of real-world superiority, constant-time latency and elimination of alert
fatigue. The experiments use controlled synthetic inputs, not real multi-day capture.

## Comparative simulation

```powershell
node .\scripts\collect-defense-evidence.mjs
go run ./cmd/evaluate-benchmark -json -baseline-days=7 -eval-days=1 -seed=42
```

The first command collects fresh fixture, five-seed, threshold-sensitivity and
streaming evidence into a unique ignored directory. The second prints a single
simulation report. Its narrative/conclusion fields are legacy generated text;
interpret numeric results using the limitations in the synthesis. A successful
comparative CLI exit means execution completed, not that accuracy targets passed.

The simulation trains five supplied device IDs, then evaluates four injected rule
changes. The comparator uses static 50 MiB/100-connection hourly thresholds.
See `go run ./cmd/evaluate-benchmark -h` for configurable days, drift, seed and
thresholds. `-out` overwrites the named file; choose a new output path.

Important: simulated ID coverage is not real device-identification accuracy;
`baselineLookupLatencyNs` is derived rather than measured; nonpositive timer
samples receive fallback durations. Neither fixture nor simulated detector timing
is capture-to-alert latency. No confidence interval or commercial comparison is
provided. See the synthesis for scoring granularity and workload limits.

## 2. Canonical Fixture Regression Suite (W2-11 / W3-12)

Run from the repository root:

```powershell
go run ./cmd/evaluate
```

Optionally save the output:

```powershell
go run ./cmd/evaluate > evaluation-report.json
```

The command prints JSON and exits with an error if evaluation fails, output cannot
be written, or any false positives or false negatives occur. Findings that differ
from expectations still appear in the report before the unsuccessful exit.

### HTTP Export (W3-12)

Start `go run ./cmd/sentinel`, then request or save the report:

```powershell
Invoke-RestMethod http://localhost:8080/api/evaluation
Invoke-WebRequest http://localhost:8080/api/evaluation -OutFile evaluation-report.json
```

The API reuses `evaluate.Run` with the HTTP request context and the same JSON
schema as the CLI. Each call trains and evaluates isolated in-memory fixtures;
it does not read or update the running application's stores. HTTP 200 means
evaluation completed, including reports with false positives/negatives. Failures
return 500; cancellation or deadline expiry returns 503. The existing CLI exit
behavior is unchanged. Latency values vary on each request.

### Scenarios

The normal fixture trains an in-memory baseline reader. The report evaluates a
24-hour-later replay of the five canonical fixtures in one-hour windows, preserving
UTC activity hours. Evaluation never updates the trained baselines.

| Scenario | Expected finding | Device |
| --- | --- | --- |
| normal-network | None | Known fixture devices |
| new-device | New device | unknown-phone |
| volume-spike | Volume spike | laptop-a |
| new-destination | New destination: storage.unrecognized.example | camera-front |
| unusual-timing | Unusual timing | printer-office |

Expected aggregate results: 4 expected changes, 4 detected changes, 4 true
positives, 0 false positives, and 0 false negatives. These totals were verified
locally. W2-10's additional mixed-traffic tests remain separate from this report.

### Definitions

- Expected changes: independently specified expected findings.
- Detected changes: actual findings returned by the detector.
- True positives: one-to-one matches on rule and device, plus destination for
  destination findings.
- False positives: unmatched detections, including extra duplicates.
- False negatives: expected findings without a matching detection.
- `detectionLatencyNs`: elapsed execution time of one detector call in nanoseconds.
  Includes feature extraction and in-memory baseline lookup; excludes training,
  collection, persistence, and report writing. A zero means the call was below
  the clock's observable resolution, not that detection was instantaneous.

---

## 3. Verification & Code Structure

```powershell
go test -v -count=1 ./internal/evaluate/... ./cmd/evaluate-benchmark/...
go run ./cmd/evaluate-benchmark
```

- `internal/evaluate/multiday.go`: multi-day dataset simulation, baseline drift handling, empirical metric calculation, and scaling benchmarks.
- `internal/evaluate/multiday_test.go`: unit tests for multi-day generation, detection accuracy, drift handling, repeatability, and cancellation.
- `internal/evaluate/comparative.go`: comparative experiment implementation contrasting conventional threshold monitoring against Sentinel behavioral analysis.
- `internal/evaluate/comparative_test.go`: comparative benchmark tests, JSON artifact serialization, and summary formatting.
- `cmd/evaluate-benchmark/main.go`: CLI benchmark runner supporting `-json` and `-out` flags.
- `cmd/evaluate-benchmark/main_test.go`: CLI integration tests.
- `internal/evaluate/report.go`: canonical fixture runner, scoring, report serialization.
- `cmd/evaluate/main.go`: runnable canonical fixture report command.
