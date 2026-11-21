# Code quality checks

Run `go vet ./...`, `go test ./...`, `npm --prefix frontend run lint`,
`npm --prefix frontend test` and `npm --prefix frontend run build`.
The final release runner executes those checks and packaging verification together.

The TypeScript linter rejects explicit `any`, missing union/enum switch cases,
hook dependency violations and any warning. It uses the project's TypeScript
configuration for type information. The compiler checks unused local declarations
and parameters and disallows switch fallthrough.

Shared network behavior belongs in `internal/netutil`: address canonicalization,
actual LAN-prefix membership, Ethernet formatting and unicast-device MAC validation.
`core.HostOnLAN` remains a compatibility wrapper; discovery, packet metadata and
API identity grouping share the same validation rather than independent copies.
Do not replace prefix membership with a general private-address test.

`internal/timeutil` centralizes lossless UTC wire timestamps and duration fallback
parsing. Each caller retains its own accepted ranges, default and zero policy.
Timezone-free observation imports remain an explicit API compatibility case.
The baseline package has no duplicate network-normalization implementation to move.

Exported shared helpers require descriptive comments and focused boundary tests.
Wrap propagated failures with `%w` when adding useful operation context; keep
validation messages and sentinel error contracts stable. Handle errors from
resource ownership and persistence explicitly. Any intentionally ignored cleanup
error needs a bounded, documented reason rather than a blanket lint suppression.
`go vet` is enforced alongside pinned production-source error-return and exported-
comment audits: errcheck v1.30.0 and revive v1.17.1. Prepare them once with
`node scripts/check-static.mjs --install-tools`; later runs use local binaries
without changing `go.mod` or downloading runtime dependencies. Tests are excluded
from these production-style checks; they remain covered by the complete test suite.
Errcheck's standard policy permits explicit blank assignments and its built-in
safe-output exclusions; passing it is not a proof that intentionally discarded
results cannot fail. Persistence and authorization errors still need code review.

Resource release uses `internal/cleanup`: secondary close/rollback/remove failures
are reported, while expected already-closed/cancelled outcomes are tolerated. This
helper must not be used to discard a primary persistence or authorization failure.
CLI output failures propagate, discovery deadline setup fails closed, and source
lock-file writes/closure are checked before collection begins.

The cleanup removed the retired direct-backend launcher environment/database/
heartbeat helpers and their obsolete tests. Shared portal, capture and process
cleanup checks remain. The separate `--clinic` scenario is intentionally retained.
Unused CSS rules were removed only when their selectors depended on a class absent
from the TypeScript source; active responsive/motion rules remain. Direct production
and development dependencies were reviewed and retained because they are used.

Traffic charts load separately from the account/dashboard code. Production chunks
are checked without increasing the warning threshold or suppressing build warnings.
Network records, local keys, captures and operator-generated artifacts are excluded
from Docker build contexts; they are not part of release inputs.
