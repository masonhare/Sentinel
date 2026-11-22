# Local file layout

With the shared-server architecture, `.sentinel/live/portal/` and
`.sentinel/demo/portal/` belong to the server. Installed desktop clients keep
their local profiles and collector databases under `%APPDATA%\Sentinel\`;
see [desktop storage and migration](desktop-architecture.md#local-data-and-security-boundaries).
The layout below also covers the retained combined launcher.

Run `./start.cmd` for real capture or `./start.cmd --demo-seed` for the clinic demo.
The launcher migrates the previous layout once, with services stopped. It keeps
accounts, database sidecars, collector credentials, email keys and TLS state together.
It refuses active locks, linked paths and destination conflicts.

```text
.sentinel/
  README.md
  live/
    README.md
    collector.db
    collector-key.txt
    portal/                 Accounts and synchronized workspace data
    captures/
    logs/
  demo/
    README.md
    collector.db
    collector-key.txt
    portal/
      portal.db
      demo-accounts.json
      <workspace-id>.db
    captures/               Manual demo captures
    legacy/                 Separate legacy CLI scenarios, when generated
    logs/
  shared/
    README.md
    config/                 Launcher and hostname configuration
    email/                  Encrypted automated sender
    server/                 Encrypted AI key and server-only setup state
    https/                  Certificates, ACME state and private DNS token
    bin/                    Rebuilt executables
    tools/                  Development tools
    checks/                 Verification output
    archive/                Intentional backups and retained captures
```

| What you need | Location |
| --- | --- |
| Real sign-in accounts, invitations and email preferences | `.sentinel/live/portal/portal.db` |
| Demo accounts and preferences | `.sentinel/demo/portal/portal.db` |
| Demo sign-in passwords | `.sentinel/demo/portal/demo-accounts.json` |
| Collected traffic, learned profiles, findings and discovery settings | `.sentinel/<live-or-demo>/collector.db` |
| Shared workspace copies | `.sentinel/<live-or-demo>/portal/<workspace-id>.db` |
| Workspace names and access membership for those IDs | That mode's `portal/portal.db` |
| Launcher overrides | `.sentinel/shared/config/desktop-launch.json` |
| HTTPS hostname and token-file configuration | `.sentinel/shared/config/public-https.json` |
| DNS token | `.sentinel/shared/https/duckdns-token.txt` |
| Automated sender credentials | `.sentinel/shared/email/` |

The real and demo collectors never share databases or pairing credentials.
Only the automated sender, launcher tools and HTTPS identity are shared.
Custom path overrides remain supported; the table describes the normal layout.

SQLite `-wal`, `-shm` and `-journal` files belong with their database. They are
not duplicate databases. Workspace copies are also intentional: they let invited
investigators view synchronized data while the collector keeps its local source.
Do not remove a workspace copy just because its filename is an identifier.

The runtime READMEs provide the same map beside the actual files. Source code,
tests and documentation stay in their existing project folders. The retained
legacy benchmark report is `docs/benchmark-evaluation-legacy.json`; generated
reports belong under `.sentinel/shared/checks/` or `output/`.
