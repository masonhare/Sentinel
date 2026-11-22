# Sentinel operational troubleshooting

Start with the failing layer: launcher, collector, portal, browser, then email.
Keep the exact error and the time it occurred. Do not share registration keys,
collector credentials, SMTP passwords, capture payloads or email encryption keys.

## Normal launch and ownership

Windows: `./start.cmd` for real capture, `./start.cmd --demo-seed` for simulation.
Linux: `sh ./start.sh`, or `sh ./start.sh --demo-seed` without capture privileges.
Use the Go version declared in `go.mod` and the project's supported Node/npm.
Prepare offline dependencies with `go mod download` and `npm --prefix frontend ci`.
`--check` validates prerequisites without starting capture; `--no-open` keeps the
browser closed. The launch terminal must remain open.

There is one **My network — Owner** per account. Invited investigator workspaces
are separate. Demo accounts, email settings and collector records are isolated
under `.sentinel/demo/`; real capture keeps its existing paths. Switching modes
does not clear either collection. Restarting the same mode retains its data. Signing out or
viewing another workspace never redirects the collector. A phone viewing the
website does not run a phone collector.

## Quick diagnosis

| Symptom | Check | Resolution |
| --- | --- | --- |
| Launcher stops before a URL appears | Printed error and `.sentinel/<live-or-demo>/logs/desktop-*/` build logs | Resolve the named dependency or occupied port, then retry. |
| Portal loads but all counts are zero | Selected workspace and collector status | A new account is empty until its local collector connects. An invited view does not collect the viewer's network. |
| Collector disconnected | Collector log, last contact, terminal still running | Restart the one-command launcher. Saved portal history is not proof of current collection. |
| Connected but capture inactive | Capture status detail and `dumpcap` process | Fix capture permissions/interface or restart the collector; do not approve baselines without coverage. |
| Dashboard data catching up while collection remains live | Backlog and acknowledged batch changing | Normal queued updates do not stop capture. Allow synchronization to catch up; do not launch a second sender on the same database. |
| Reset button disabled | Owner account and collector connection | Reset requires the connected collector. Investigators cannot reset. |
| Two former live/demo owner entries | Restart using current launcher | Startup consolidates duplicates, transfers invitations and preserves SMTP settings. Old workspace links redirect. |
| Finding badge differs from email outcome | Settings email history versus finding notification badge | Email delivery and legacy webhook delivery are distinct channels. |

## Windows: Wireshark, Npcap and adapters

1. Check that Wireshark installed `dumpcap.exe` and that Npcap is installed.
   Run `& "$env:ProgramFiles\Wireshark\dumpcap.exe" -D` in PowerShell.
2. If listing fails, repair the capture installation. If Npcap was restricted to
   administrators, use an appropriately authorized capture account. Do not run
   the whole portal as administrator merely to bypass a missing capture driver.
3. Check `Get-NetAdapter` and `Get-NetIPConfiguration`. Choose the actual active
   Wi-Fi/Ethernet adapter, not an idle VPN, virtual adapter or loopback interface.
   An explicit `--interface` accepts a dumpcap name/identifier or supported index;
   saved numeric indices can change after driver updates.
4. If Windows reports that an executable is in use during rebuild, stop the
   previous launch terminal. The launcher refuses to take over occupied ports.

Ordinary adapter capture sees traffic delivered to that interface, including its
own conversations and received broadcasts. Discovery does not imply that packets
between two other Wi-Fi clients are visible. A Pi or container does not change
that placement limitation.

## Linux: permissions and systemd

Run `dumpcap -D`, `ip address`, and `dumpcap -i INTERFACE -L` before live launch.
The launcher uses the requested interface or an active non-loopback IPv4 adapter;
specify `--interface NAME` on a multi-homed host.

Use the distribution's Wireshark capture-group/capability configuration rather
than running the browser or portal as root. Inspect `getcap "$(command -v dumpcap)"`
and the service user's group membership. Capture can require `CAP_NET_RAW` and
`CAP_NET_ADMIN`; grant only the capabilities needed for the capture helper.
Group changes require a new login/service session.
[Wireshark capture privileges](https://wiki.wireshark.org/CaptureSetup/CapturePrivileges).

For systemd, inspect `systemctl status UNIT`, `journalctl -u UNIT`, and
`systemctl cat UNIT`. Confirm `User`, `WorkingDirectory`, `ExecStart`, writable
database directories, and the capture executable path. `PrivateNetwork=yes`
isolates the service from host interfaces. `RestrictAddressFamilies` must permit
the address families actually used by capture/synchronization. Capability bounding
sets cannot omit a capability needed by the helper. `NoNewPrivileges=yes` can
prevent acquiring helper file capabilities: configure the service's capability
model deliberately rather than disabling every sandbox setting.
[systemd execution settings](https://www.freedesktop.org/software/systemd/man/latest/systemd.exec.html).

## Docker: networking and packaging

Use `docker info` to confirm that the engine is running. On Windows, a present
Docker CLI with a missing `dockerDesktopLinuxEngine` pipe means the Linux engine
is not ready. Start Docker Desktop and wait for the engine before release checks.

A bridge-network container observes its own network namespace. Publishing a web
port makes the website reachable; it does not mirror the host's Wi-Fi packets.
Linux host networking has different visibility from bridge networking, and Docker
Desktop host networking has platform limitations. NetFlow requires an explicitly
configured exporter and UDP mapping; it is not packet capture. Do not use a fully
privileged container as a substitute for placing/configuring collection properly.
[Docker host networking](https://docs.docker.com/engine/network/drivers/host/).

The packaging check uses isolated fixture containers, verifies non-root execution,
and removes only containers it created. It does not prove physical Pi performance
or lossless/whole-network capture.

## Ports, browser access and certificates

The shared portal normally listens internally on `127.0.0.1:8083`. Configured LAN
sharing opens the private-IP HTTPS address (this installation uses port `8443`).
The separate legacy clinic/fixture service uses `8080`; Vite development uses
`5173`. These are different launch modes, not separate owner datasets.

On Windows inspect `Get-NetTCPConnection -State Listen` and the owning process ID.
On Linux use `ss -ltnp`. Stop the known previous Sentinel launcher with Ctrl+C.
Do not terminate every Node process or disable the firewall globally. The launcher
checks both loopback families and the configured LAN listener before building.

If a phone cannot connect, check the exact private IP and port, that it shares the
regular LAN, and that VPN/guest isolation is not interfering. Check Chrome's local
network/Nearby devices permission when applicable. Verify an inbound private-LAN
firewall rule for the portal executable and configured port. A LAN link is not
automatically reachable from an outside IT provider's network.

A certificate warning is distinct from a connection failure. The served certificate
must cover the current private IP, be within its validity period, and chain to the
CA trusted by each device/browser. Do not disable TLS verification or treat bypassing
a warning as a successful trust test. The launcher now detects LAN addresses on each run. Legacy TLS is retained only when
it matches the current address; otherwise trust `.sentinel/shared/https/local/sentinel-lan-ca.crt`
once. Restart the launcher when
the LAN address/certificate changes. See [collector/portal setup](collector-portal.md).

## SQLite locks, storage and resets

Use a local writable directory with adequate free space. The collector and portal
use different databases; never point two collectors at one source file. Avoid
running a live SQLite database over a network share or concurrently copying its
files through a synchronization service. For this OneDrive-hosted checkout, avoid
simultaneous cloud synchronization of active database files; use a local storage
path in launcher settings when it causes contention.

`database is locked` means check for another writer, a long transaction, a backup
program, or a second launcher. SQLite WAL and SHM files belong with their database.
Do not delete `-wal`/`-shm` while any process is using it; committed data may live in
the WAL. Use SQLite backup/checkpoint procedures with services stopped as needed.

`portal.lock` and `*.collector.lock` prevent duplicate processes. After a forced
shutdown, `start.cmd` automatically removes a stale marker only when the operating
system confirms its recorded process no longer exists. Running processes, invalid
markers and permission failures are left untouched. If a lock remains, verify the
recorded PID and executable before manual recovery. Never remove a running
process's lock. Normal launcher cleanup removes only locks it owns.

Owner **Settings → Reset network data** requires `RESET NETWORK` confirmation.
It clears network records and review notes in both copies while preserving accounts,
invitations and sender settings. New traffic can repopulate counts immediately.
A timeout is an uncertain outcome: inspect current state before repeating it.
Interrupted transitions recover from durable reset records; old batches are rejected.
An unexplained generation/source mismatch fails closed; do not edit generation IDs
or sender cursors to force old observations back into the workspace.

## Email, webhooks and reports

For SMTP, verify sender/username, TLS transport, configured recipients, and account
eligibility. Gmail app passwords are separate from the Gmail login password and
require eligible 2-Step Verification settings.
[Google app-password requirements](https://support.google.com/accounts/answer/185833).
Enter secrets privately in owner Settings. `tech@clinic.test` is a demo account
identifier, not a deliverable mailbox. Preserve the portal email encryption key
when moving its database; changing that key does not repair a saved password.

**Accepted** means the SMTP server accepted a message, not inbox placement or reading.
Check spam. **Uncertain** means inspect the inbox before retrying, to avoid duplicates.
Automatic alert count can be lower than finding count because of severity thresholds,
activation/freshness checks, event cooldowns, and hourly limits. Check the recorded
reason. Digests and audits have separate schedules and recipients. A report email
does not grant workspace access: send a separate invitation.

Webhook failures require checking the configured endpoint, DNS, outbound firewall,
TLS trust, receiver status and request timeout. Preserve certificate verification.
Inspect diagnostics before increasing timeout; a larger timeout does not repair an
unreachable receiver. SMTP retry state and webhook notification state are separate.

Gmail may display an HTML attachment's source in its preview. Download the report
and open the saved `.html` in a browser. It is a snapshot; portal evidence may be
newer. Manual IT replies use the manager's Reply-To inbox and are not imported as
Sentinel comments. Save investigation conclusions inside the portal separately.

## Final verification and escalation

Prepare developer audit tools once with `node scripts/check-static.mjs --install-tools`.
Run `powershell -File scripts/check-release-week9.ps1` or
`sh scripts/check-release-week9.sh`. The explicit `--skip-docker` option records
incomplete container verification; `--live-capture` adds isolated capture checks
on Windows. Neither option means an actual business workspace was reset.

Reports and logs are under `.sentinel/release-week9-*/`. Include the failed step,
platform/tool versions, listener status, collector freshness and sanitized error.
Review [release readiness](release-readiness.md) before publishing. A passing build
does not supply project licensing terms, a clean Git tree or native Linux/Pi test
evidence that was not actually collected.
