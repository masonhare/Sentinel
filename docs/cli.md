# Command-line tools (W9-05)

The five original operator tools share help, version, configuration, diagnostics
and exit-code conventions. The account portal, collector and certificate launcher
remain separate commands; this task does not replace their authentication or lifecycle.
Existing scripts and the `-database` spelling continue to work.

## Common options

| Option | Behavior |
| --- | --- |
| `-help`, `--help`, `-h` | Print usage and exit successfully without starting work. |
| `-version`, `--version` | Print command version, Go version and build revision; no work starts. Combine with `-json` for version JSON. |
| `-config PATH` | Load a JSON object of that command's flag defaults, limited to 64 KiB. Explicit command-line flags take precedence. Unknown keys and unsupported value types fail clearly. |
| `-db PATH` | Alias for `-database` in `sentinel` and `sentinel-prune`. The other three commands recognize it and explain their supported input instead of opening an unrelated database. |
| `-json` | Machine-readable report output; the long-running `sentinel` service uses newline-delimited JSON log objects. |
| `-verbose` | Extra operator diagnostics on stderr, separate from report data on stdout. |

Single-dash and double-dash spellings work for command-specific flags too. Boolean
values can use `-json=true` or `-json=false`. Help/version take precedence over
reading a configuration file. Positional arguments are rejected.

Database scope is intentional: `report-summary` reads from a running service using
`-url`; the two benchmarks evaluate synthetic workloads in memory. An accepted but
ignored database argument would misrepresent which data was analyzed, so a nonempty
`-db` on those commands is a configuration error with a specific alternative.

## Configure defaults

For example, save this as a local `prune-options.json`:

```json
{
  "days": 30,
  "batch": 1000,
  "apply": false,
  "json": true
}
```

Then preview an existing database:

```powershell
go run ./cmd/sentinel-prune --config .\prune-options.json --db .\recording.db
```

It deletes nothing unless `-apply` is explicitly enabled in the selected options.
Use flag names as JSON keys without the leading dash. Values are strings, numbers
or booleans; durations are strings such as `"1s"`, and list options retain their
comma-separated string syntax. Do not put the same database under conflicting
`db` and `database` keys. Existing `SENTINEL_*` environment defaults still apply
to the service before file/CLI overrides. Sender passwords and portal credentials
are not part of these CLI configuration files.

## Tools and progress

### `sentinel`

Uses the existing standalone service and capture/analysis configuration. Added
overrides include `-db`/`-database`, `-port`, `-collector`, `-pcap`, `-flow` and
`-analysis-interval`. The selected source must still pass normal configuration
validation. Demo flags continue to use their isolated demo behavior.

`-json` wraps textual service output as one object per line with UTC `time` and
`message` fields. It is a log stream, not one finite report document. Concurrent
log writes are serialized and partial lines are completed before being encoded.
This does not add account-portal credentials to the legacy standalone API.

### `sentinel-prune`

Requires an existing readable SQLite file. The default is a preview; `-apply`
deletes eligible raw observations in bounded transactions. An interactive terminal
shows the actual committed deleted/eligible counts and a progress bar. Cancellation
does not undo earlier committed batches; the result reports those deletions.
Findings, baseline evidence, investigation history and capture files are untouched.

Interactive output is a short readable result; `-json` or redirected stdout retains
the JSON result used by existing scripts. `-days 0` reports that pruning is disabled.
Verbose diagnostics show preview counts without claiming that rows were deleted.

### `report-summary`

Exports the running standalone service's saved audit report using `-url`, optional
`-start`/`-end`, `-format` and `-out`. `-json` selects the JSON format. Existing
`SENTINEL_AUTH_TOKEN` integration remains available; this is not a substitute for
an authenticated portal account. Use the portal website's export/email actions for
its workspace-scoped audits. Output files must have a new filename.

### `benchmark-stream`

Runs the existing buffer, PCAP or NetFlow synthetic workloads. Interactive/verbose
progress shows actual processed records per second and current Go heap usage.
PCAP packets, NetFlow records and synthetic buffer observations are different units;
the workload label is retained. These diagnostics are not physical-network coverage
measurements or process RSS.

`-quick` selects smaller presets; explicitly supplied options, including options from
the JSON configuration file, override those presets. `-out-md` and `-out-json` create
new artifacts without overwriting existing reports. For comparable performance
measurements, use redirected/JSON output without `-verbose`: live diagnostics add
sampling/display overhead and are only installed when requested or interactive.

### `evaluate-benchmark`

Runs the existing synthetic comparative experiment and prints genuine phase
boundaries/durations for workload generation, baseline training, controlled behavior
evaluation, conventional monitoring, scaling and scoring. The baseline/detector and
scoring rules are unchanged. Simulated days describe generated data, not days of
wall-clock waiting. `-out` creates a new JSON report; `-json` emits JSON on stdout.

## Output and exit codes

ANSI severity labels, bold headings, dim metadata and animated progress require
terminal stdout and stderr, supported console styling, and JSON output off.
`NO_COLOR` (including `NO_COLOR=1`) or `TERM=dumb` disables styling/animation.
Redirection/pipes suppress terminal escapes. Verbose plain-text progress can still
be requested on stderr without corrupting JSON reports on stdout. Live displays
are rate-limited to at most four updates per second, plus a final completion line.

| Exit code | Meaning |
| --- | --- |
| `0` | Success, help or version output. |
| `1` | Operational failure, such as a network request, database operation, capture decoding or output write failure. |
| `2` | Invalid arguments/configuration, missing/unreadable explicit input, conflicting aliases, or an existing artifact filename. |

`go run` is a build-and-run wrapper and can itself return a different failure code.
Invoke a built executable when a script needs the tool's exact `0/1/2` status.
Builds can inject a release version through the `project-sentinel/internal/cli.Version`
linker variable; otherwise version output honestly identifies a development build.

Verification builds all five executables in a temporary directory, checks both help
spellings, JSON version output, configuration precedence, no-color output and real
process exit codes. Tests also check committed pruning progress, measured benchmark
samples, evaluation phases, report-file preservation and concurrent JSON log writes.
No verification command prunes the user's live database or restarts the live portal.
