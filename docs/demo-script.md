# Live simulation walkthrough (W8-17)

Prepare dependencies once:

```powershell
go mod download
npm --prefix frontend ci
```

Stop any existing launcher using port 8080, then run:

```powershell
.\start.cmd --demo-seed
```

Open http://127.0.0.1:8080/. This builds and serves the existing Sentinel application.
The legacy flag name is retained; startup no longer seeds historical network data.

1. **Watch discovery:** starts at zero addresses and zero baselines. The first devices appear after two seconds; nine arrive in the first six seconds. Additions taper, with a burst around three minutes and another around twelve minutes. Later arrivals continue at a slower rate, up to 72 fixture endpoints. Identity checks run in the production discovery engine, using fixture responses instead of network I/O.
2. **Train manually:** choose the 10-second learning period, click Start baseline learning, allow about 90 seconds, and click Review proposed baselines. Select individual ready profiles and Approve selected. No profiles are trained or approved automatically. Standard learning retains its normal duration. Late arrivals need their own sufficient activity and approval.
3. **Watch findings:** approved devices emit frequent small destination changes, less frequent moderate volume excursions, occasional large transfers and very rare extreme novel transfers. The existing detector and severity policy assign findings from the evidence. No risk field is randomly assigned or injected into the findings store.
4. **Review and export:** inspect Alerts, save notes/status changes, view device/behavioral history and export the audit. These use the same APIs/stores as live capture and update automatically. History reflects only this session's generated activity and operator actions.
5. **Reset:** Settings > Reset network data clears only the active isolated database. Device arrival starts over from zero after the reset cutover. No baseline approval survives reset.

Low-risk novelty is generated on a 30-second cadence across rotating devices;
moderate volume opportunities recur every two minutes, large transfers every
eight minutes, and extreme-transfer opportunities every thirty minutes. These are
traffic-generation schedules, not guaranteed finding counts: window sizes,
approved profiles, activity and the actual risk rules determine the resulting mix.

**Critical has real prerequisites.** The production policy requires at least 100 MB,
50 times the approved upper volume, five observations, a novel destination and
activity outside a mature approved schedule. A short training session does not
establish that schedule, so Critical stays zero until those conditions can be met.
The simulator preserves this rule rather than manufacturing a critical finding.
Newly untrained sessions do not emit baseline-deviation alerts before monitoring
has been enabled through approval, matching live behavior.

The entire UI, discovery engine, classifier, learning, risk, review, drift and
reporting paths are shared. Only the observation and discovery input providers
are synthetic. A global banner identifies the simulated source. Drift retains
its real three-hour evidence requirements. Physical LAN probes are disabled. AI explanations use the configured provider only when you explicitly set its key/endpoint/model and click Generate explanation; otherwise the shared local-template fallback applies. Webhooks and one-minute digests use a process-owned loopback receiver; the existing sender measures actual delivery latency and status. The receiver returns 503 on every fifth valid request and 204 otherwise, exercising notification failures locally.

Every launch creates a new `.sentinel/demo-defense-*/demo.db`; user live databases,
captures, logs and reports are untouched. Ctrl+C stops the launcher. The standalone
`go run ./cmd/sentinel-demo-seed` command still generates the fixed historical
reference dataset for reproducible evaluator tests; it is not used at startup.


## Measured diagnostics

The simulator uses the production bounded buffer (10,000 entries), one-second
measurement buckets and five-second flushes. Occupancy grows between flushes and
can legitimately be zero immediately afterward. Driver/socket loss remains Not
measured because those physical inputs are not used. New arrivals trigger fresh
subnet searches; responder totals describe the latest completed search, while
inventory includes addresses learned through both traffic and discovery. Low or
zero losses and initial empty baselines are valid values, not missing fixtures.

## Full workflow verification (W8-05 / W8-08)

```powershell
go test -v -count=1 -timeout 45s ./internal/app -run TestEndToEndAuthenticatedStreamingWorkflow
go test -count=1 -timeout 120s ./internal/demo ./internal/alert ./internal/detect ./internal/discovery ./internal/store ./internal/httpapi
```

These checks use disposable stores and loopback receivers. The first command
verifies authenticated streaming-to-learning-to-drift-to-review-to-export and
actual pruning CLI preview/apply while preserving investigation history.
