# Evaluation metrics report (W2-11)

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

## HTTP export (W3-12)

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

## Scenarios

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

## Definitions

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

Latency varies by machine and run. It is not live network event-to-alert delay,
and is not calculated by subtracting historical fixture timestamps from today.
Repeatability tests compare findings and counts, excluding execution durations.

These are small controlled regression fixtures, not a real-world accuracy or
performance benchmark. The normal evaluation is a later replay of the training
pattern, not an independently collected sample.

The existing change model has no rule field, so evaluation reads the rule from
the detector's stable ID prefix. Unknown prefixes count as unmatched findings.
Update this adapter if that ID format changes.

## Verification and files

```powershell
go test ./...
go build ./...
go run ./cmd/evaluate
```

- `internal/evaluate/report.go`: fixture runner, scoring, report serialization.
- `internal/evaluate/report_test.go`: correct and incorrect scoring, repeatability,
  JSON preservation, cancellation, and output failures.
- `cmd/evaluate/main.go`: runnable report command.

This command does not implement W2-12 application wiring or start network capture.
