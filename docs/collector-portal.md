# Connect a local collector to the shared portal (W9-10)

The portal hosts accounts, workspace views and investigation history. A separate
collector runs local capture, discovery, statistical learning and detection, then
sends metadata outbound to its paired workspace. Browser login, logout and workspace
selection do not start, stop or redirect capture. Raw PCAP files stay on the
collector computer.

## One-command desktop launch

Run `.\start.cmd` for real visible network traffic, or `.\start.cmd --demo-seed`
for progressive simulation. Both commands build and start the shared portal,
website and collector. They automatically detect and open the current private-IP HTTPS
address for both owner and invited investigator views. If LAN sharing is explicitly
disabled or no suitable private adapter is available, they open `http://127.0.0.1:8083/`. No separate portal or
collector commands are required.

Each account has one **My network — Owner** collection, plus workspaces it is
invited to investigate. The desktop launcher connects its local collector to the
existing owner workspace automatically, with no collector setup form or key entry.
Live and demo launches use separate account stores, source databases, machine
credentials and email settings. Switching modes does not clear the other mode.
Restarting the same mode keeps its current data.
Selecting an invited workspace or signing out cannot redirect local collection.

Previous live/demo owner workspace duplicates are consolidated at portal startup.
The active machine pairing chooses the retained workspace. Investigator memberships
and invitations move to it; old workspace links redirect to it. Account credentials
and SMTP settings are retained. The retired duplicate's network history is cleared.

Accounts, invitations and email settings remain in `.sentinel/live/portal/`; the default
local source database and credential are `.sentinel/collector.db` and
`.sentinel/desktop-key.txt`. Existing paths can be retained with the launch settings
below. These internal files do not create additional owner workspaces.
Demo state is entirely under `.sentinel/demo/`, including `portal/portal.db`,
`collector.db`, and `collector-key.txt`. Real-mode data/credential overrides in
`desktop-launch.json` do not apply to demo mode; LAN TLS and address settings can
be shared. The demo accounts are John Manager (`john@clinic.com`) and Bob IT
(`tech@clinic.test`), with generated passwords in `portal/demo-accounts.json`.
Bob is not invited to the clinic until the manager explicitly creates an invitation
and Bob accepts it. The progressive source uses the nine clinic device identities.
The separate `--clinic` preloaded scenario remains unchanged.

Keep the launch terminal running. Chrome as manager and Edge as technician can
show the same invited workspace side by side, each signed into its own account.
Signing out or closing a browser leaves collection running. Ctrl+C in the launch
terminal stops the portal and collector; the website is then unavailable until
restarted. A collector interruption alone stops live updates while the running
portal can still show synchronized history.

The launcher detects the active private IPv4 address on each run, preferring the
physical default-route adapter and excluding VM-only interfaces. A saved legacy
`lanAddress` supplies only the port; its old IP is ignored. No address edit is
needed after DHCP changes. Use `lanPort` to choose another port or
`lanSharing: false` for an explicitly local-only portal. If no suitable private
adapter is available, the launcher uses loopback for that run.

Matching, unexpired configured TLS files remain usable. Otherwise the launcher
maintains `.sentinel/shared/https/local/` and reissues the server certificate for the
current IP under one persistent local CA. Trust `sentinel-lan-ca.crt` from that
directory once on client devices; old temporary CAs cannot sign new addresses.
Keep `ca.key` and `server.key` private on the host. A changed IP still requires a
new URL/bookmark, but it does not require a new CA installation. Renewal happens
at launch, so restart the launcher after an address changes while running.
Private-IP invitation and email links use the running portal's current address;
deliberately configured public DNS/proxy email URLs are preserved.

Local options remain in `.sentinel/shared/config/desktop-launch.json` (not committed), for example:

```json
{
  "lanPort": 8443,
  "tlsCert": ".sentinel/lan-tls-20261119-v2/server.crt",
  "tlsKey": ".sentinel/lan-tls-20261119-v2/server.key",
  "credentialFile": ".sentinel/live/collector-key.txt",
  "database": ".sentinel/live/collector.db"
}
```

Use this only with your actual private address, trusted certificate files and
existing pairing file. Both local and LAN addresses serve the same portal and
database. No certificates or credentials belong in Git. `--check` validates
prerequisites without starting services or capture.

SMTP alerts, digests, audit delivery and optional invitation emails are configured
in portal Settings; see [email delivery](email-delivery.md). Simulation disables
real capture and discovery, but configured email and AI requests still execute.

## Advanced: run services separately

The following commands are for a separately hosted portal or collector. Normal
desktop use needs only `start.cmd` or `start.cmd --demo-seed`.

Start the portal with `.\start-portal.cmd --listen 127.0.0.1:8083`. As the owner,
create a collector credential in **Workspace access**, save it privately, then run:

```powershell
.\start-collector.cmd --demo-seed --portal http://127.0.0.1:8083 --credential-file .sentinel/demo/collector-key.txt
```

The collector synchronizes metadata and acknowledges learning commands from the
owner. The technician can comment and record outcomes in the shared workspace.
Their own workspace requires a separately connected collector to contain data.

## Capture real visible traffic

Choose a capture interface using the installed Wireshark dumpcap:

```powershell
& "$env:ProgramFiles\Wireshark\dumpcap.exe" -D
.\start-collector.cmd --interface INTERFACE_ID --portal http://127.0.0.1:8083 --credential-file .sentinel/live-collector-key.txt
```

Create a credential in an empty **real-network** workspace for that source; do not
reuse the simulation workspace or credential. The managed capture defaults to
`.sentinel/live/collector.db`. Use `--dumpcap PATH` if dumpcap is installed elsewhere.
The collector starts dumpcap, ingests its growing PCAP through the existing pipeline
and uses the existing supervisor for coverage heartbeats. Selecting an interface
does not grant visibility of traffic it cannot receive.

Alternatively, `--pcap PATH` reads an existing growing capture without managing its
writer. Because that mode cannot verify whether the writer is alive, it does not
invent healthy capture heartbeats. Recorded observations can synchronize while
capture readiness remains unverified. Use managed `--interface` capture for verified
live learning. PCAP stays local; captures are retained locally and must be managed
according to available disk space.

## Synchronization contract and limits

- Exactly one source is bound to a workspace. Pairing first requires an empty
  workspace; imported history is not silently merged with an independent source.
  Rotating a credential revokes the old credential but preserves the source binding
  and saved history. Switching to a different source requires a new empty workspace
  and source database. An owner-confirmed network reset keeps the same source and
  workspace while advancing a verified reset generation and clearing both copies.
- The source persists its identity, acknowledged position, mutable-row fingerprints,
  last command outcomes, and one pending batch in its local database. The pending
  batch is retried exactly after a lost response or process restart. Receipt and
  metadata rows commit together at the portal; retries do not duplicate counts.
- Batches contain at most 40 rows from each of four allow-listed metadata tables:
  observations, current baselines, findings and persisted learning/identity state.
  Current snapshots also include learning/discovery status, source reset generation,
  capture-state measurement time, latest observation time and backlog. No arbitrary
  database table, raw packet payload or remote shell operation is accepted.
- Requests and the durable pending payload are capped at 2 MiB. Oversized evidence or
  learning state stops synchronization with an explicit error instead of allocating
  an unlimited queue or silently dropping it. Existing source storage is the backlog;
  the collector enables the existing 30-day observation retention policy. If an
  outage outlasts local retention, pruned unsent data cannot later be recovered.
- The source sends once per second after successful exchanges, with bounded retry
  backoff up to 8 seconds and a 5-second HTTP timeout. Large initial histories can
  take time at the bounded batch rate. The website polls; arrival is not instantaneous.
  No broad throughput, CPU or RAM claim follows from the local demo test.
- Mutable records are rescanned in bounded pages and transmitted only when changed.
  Observation IDs and original nanosecond timestamps are preserved. Catch-up history
  retains its original time; a newly received batch is not automatically fresh traffic.
  Source-side deletions are not deletion commands for retained portal history.
- Investigation comments and review outcomes live centrally in the portal and are
  overlaid on source findings. Incoming rows cannot replace them. Re-baselining and
  detection still run locally; preserved baseline/identity state supports portal views.
- Owner commands are allow-listed, bounded to one outstanding command per workspace,
  expire after 10 seconds, and require a connected collector. Old reset generations
  are rejected. Execution is recorded before performing the command so a crash yields
  an explicit uncertain outcome rather than silently repeating approval. Check current
  state before retrying an uncertain or timed-out command.

## Status and recovery

The website shows collector connection separately from capture readiness, with last
contact, last recorded observation, synchronization backlog and acknowledged batch.
A 15-second contact timeout marks the collector disconnected. Capture measurements
older than 15 seconds are stale, even if a queued batch has just reached the portal.
Keep clocks synchronized; substantially skewed clocks cannot establish fresh capture.

- Stop the managed dumpcap process while leaving the collector running: the portal
  shows **Capture inactive**, with the reason, while synchronized history remains
  accessible. Restart the collector to resume managed capture. This differs from
  stopping the collector itself.
- Stop the collector terminal: live updates become unavailable after the timeout;
  saved workspace history and central comments remain accessible while the portal runs.
- Stop the portal terminal: collector capture/analysis can continue locally and its
  pending metadata retries. Browser data becomes stale and saving is disabled until
  connectivity returns. Do not treat unacknowledged writes as saved.
- Restart with the same source database, portal directory and credential: retries
  resume without reseeding history. Rotating/revoking a collector credential does not
  delete saved evidence. Signing out a person does not revoke the machine credential.
- A changed reset generation fails closed; old queued data cannot restore cleared
  records. Owners can now use **Settings → Reset network data** after typing RESET NETWORK. The connected collector clears its local network history, then the portal clears that workspace’s synchronized evidence and review notes after receiving the matching reset acknowledgement. Old batches are rejected and new traffic resumes. Accounts, invitations, credentials, email settings and other workspaces remain. Pending network emails are cancelled; previously submitted messages and exported files cannot be recalled. Offline collectors cannot receive reset commands.
- Close processes cleanly with Ctrl+C. After an abnormal termination, `start.cmd`
  recovers `portal.lock` and `DATABASE_PATH.collector.lock` only when the OS confirms
  the recorded process is gone. Uncertain or running owners remain protected;
  verify those manually. No database or account data is removed.

## LAN verification

The second client may be another computer **or a phone browser**. A phone need not
run a collector to investigate an invited workspace. Use one portal, not a second
portal database on the phone.

For a private test installation, generate a seven-day certificate for the host's
current private LAN IP (replace `LAN_IP` with that address):

```powershell
go run ./cmd/sentinel-lan-cert --ip LAN_IP --out .sentinel/lan-tls
.\start-portal.cmd --listen 127.0.0.1:8083 --lan-listen LAN_IP:8443 --tls-cert .sentinel/lan-tls/server.crt --tls-key .sentinel/lan-tls/server.key
```

The two listeners use the same handler, accounts, workspace stores and central
history. Localhost remains HTTP only on loopback; LAN sign-in remains HTTPS. LAN
invitations use the configured HTTPS address even when the owner creates them from
localhost. Do not give a remote client an invitation pointing at `127.0.0.1`.

Only the public `sentinel-lan-ca.crt` goes to the phone/other collector. Keep
`server.key` private on the server. The generator does not save the CA signing key
and refuses to overwrite an existing certificate set. Check the printed CA SHA-256
fingerprint when transferring the public certificate. On Android, install the
public file through Settings as a **CA certificate**, not a Wi-Fi/VPN certificate.
Remove the test CA from the phone after testing. Proceeding past Chrome's unsafe
connection warning proves reachability, not trusted HTTPS verification.

Chrome on recent Android versions may require **Nearby devices / Local network**
permission under Android Settings > Apps > Chrome > Permissions. A denied permission
can produce `ERR_TOO_MANY_RETRIES` before any connection reaches the server. See
[the Chromium report](https://issues.chromium.org/issues/585631949) and
[Google's certificate instructions](https://support.google.com/pixelphone/answer/2844832?hl=en).

For an independent collector using this private CA:

```powershell
.\start-collector.cmd --demo-seed --portal https://LAN_IP:8443 --credential-file COLLECTOR_KEY_FILE --ca-file PUBLIC_CA_FILE
```

`--ca-file` extends the trusted root pool and keeps certificate-chain and hostname
verification enabled. Collectors require HTTPS beyond loopback and
verify certificates; there is no certificate-verification bypass or automatic public
tunnel. Selectively allow the portal port through the host firewall for the intended
private LAN. Do not expose it publicly for this exercise.

The one-computer recording uses two independent browser sessions and two service
processes. A separate verification on a second physical device must check the same
workspace, invitation boundaries, comments, live updates and failure states through
the LAN URL. Local automated tests and one-machine process tests do not establish
that a particular second device's network permission or certificate trust is configured.
External-provider access from another network still needs an authorized VPN or later
reachable deployment; an invitation alone does not provide connectivity.

Optional diagnosis: `--lan-probe-listen LAN_IP:8444` serves only a static public
`/healthz` response. All portal/account routes return 404 on that listener. It never
accepts credentials or serves network data. Omit this option after connectivity is
diagnosed; do not use it as an HTTP alternative for signing into the portal.

## Verification performed

Local process verification used an isolated portal and independently running
progressive-simulation collector, with two named accounts. It verified invitation
membership, pairing, an acknowledged learning start, real-time coverage sufficiency,
review/approval, shared device evidence, an empty technician-owned workspace,
continued synchronization after manager sign-out, and disconnected status with
retained history after collector termination. It did not use the user's portal
accounts or live home-network capture.

Automated tests additionally cover lost-response retries, sender restart, preserved
nanosecond timestamps, revocation/rotation, reset/source-mode rejection, retained
central comments, stale capture measurements, and investigator control restrictions.
The full Go suite and 80 frontend tests passed during implementation.

An in-process idle synchronization benchmark on this Windows/AMD Ryzen 9 6900HS
machine measured approximately 4.29 ms per exchange, 29,386 allocated bytes and
530 allocations per operation. These are Go allocation/processing measurements
with temporary SQLite stores and an in-process HTTP transport, not network bandwidth,
process RSS, full-load throughput or physical LAN propagation measurements.

Additional managed Wi-Fi capture verification on November 19, 2026 used disposable
accounts and a separate source/workspace. Captured traffic reached the portal;
portal process termination/restart retained sessions and source identity and resumed
synchronization, and collector termination retained accessible portal history.
The test enabled the installed dumpcap only for its bounded run and kept PCAP local.

During approximately one minute of steady-state sampling, the collector process
used 9.78% of one CPU core and at most 78.91 MiB private memory; the portal used
0.41% of one core and at most 61.82 MiB private memory. These process figures exclude
the dumpcap child process. Maximum sampled backlog was 54 rows and the greatest age
of the latest synchronized observation was 1.86 seconds. Across the recorded 64
acknowledged exchanges, application request bodies totaled 1,507,220 bytes and
response bodies 1,911 bytes; the greatest HTTP round trip was 16.55 ms. Payload byte
counts exclude TCP/TLS overhead. Observation age is not a measured phone rendering
delay, and this short run is not a claim of indefinite stability or high-load capacity.

`scripts/verify-collector-process.ps1 -Interface INTERFACE_ID -Seconds 60` reproduces
the isolated managed capture/recovery check and records local evidence under
`.sentinel/verification-*`. Build `.sentinel/qa-portal.exe` and
`.sentinel/qa-collector.exe` from the corresponding commands first. The first run's
elapsed field included recovery time; sampling and recovery are separated in the
current runner. Do not share its private captures or pairing files.

A repeat managed Wi-Fi run after the capture-state and Settings changes measured
30.29 seconds of steady-state sampling: collector CPU 7.95% of one core, portal CPU
0.26%, peak private memory 76.14/60.77 MiB, zero sampled backlog, and maximum latest
observation age 1.53 seconds. It also verified stopping only dumpcap leaves the
collector connected with **Capture inactive**, then stopping the collector preserves
portal history. Interface numeric indexes had changed on Windows; use the stable
adapter identifier printed by `dumpcap -D` when reproducing a check.

The full Go suite, 81 frontend tests, two additional Settings regression tests,
frontend lint and production build passed after the Settings restoration. The
existing large-bundle build warning remains a separate frontend optimization item.

Android physical-device access was confirmed after enabling Chrome's Nearby devices
permission. The user confirmed that the separately signed-in invited technician on
the phone sees the laptop owner's workspace data. The user also reported installing
the corrected CA certificate. On November 19, 2026, the user explicitly confirmed
both final manual checks: Android Chrome opens Sentinel without a certificate warning,
and an investigation comment saved from the phone technician account appears on the
laptop owner's view. This completes the physical second-device acceptance check for
W9-10; it does not establish external access beyond the tested private LAN.

## Settings in the shared portal

The original Service Configuration layout is retained: Service & HTTP, Collection &
Scheduler, Storage, Changing configuration, and owner diagnostics. A Workspace
connection section adds synchronization timestamps, backlog and capture details.
Portal settings describe the portal process; collector settings and diagnostics are
bounded metadata snapshots from the paired source, not the portal computer's capture.
Disconnected telemetry remains historical and cannot claim running capture.

Individual sessions replace shared API-token authentication in portal mode.
Investigators see workspace status and configuration without owner diagnostics or
collector controls. The old standalone Settings screen remains available in the
legacy launcher. Owners can reset their network data from Settings while their
collector is online. Owners configure recipients and notification preferences;
the operator configures the shared SMTP sender outside the website.
See `docs/email-delivery.md` for the W9-08 workflow and acceptance status.


## First launch on another computer

For the complete sequence, including external account setup, sender choices and
trusted LAN HTTPS, use the [Windows setup guide](windows-setup.md).

Pull the version containing these launcher changes and install the prerequisites
listed in the README. On Windows, real capture needs Go, Node.js and Wireshark
with Npcap. Then run:

```powershell
.\start.cmd
```

For the isolated clinic demo, use:

```powershell
.\start.cmd --demo-seed
```

No DuckDNS account or hostname is required to start Sentinel. By default, the
launcher detects this computer's private LAN address, generates its own local
HTTPS certificate, and opens an address such as `https://192.168.1.20:8443`.
This is HTTPS, not plain HTTP on the LAN. Browsers will show a certificate warning
until the host's generated local CA is trusted on each client device/browser:

```text
.sentinel/shared/https/local/sentinel-lan-ca.crt
```

Use only the CA generated by the intended Sentinel host. Do not share `ca.key`
or `server.key`. The certificate warning does not mean the server failed to
start, but bypassing it is not a completed HTTPS trust setup.

The loopback address `http://127.0.0.1:8083` is used internally and can be used on
the host computer. It is the browser fallback when LAN sharing is disabled or
no suitable private adapter exists; other computers cannot use that address to
reach the host.

For browser-trusted HTTPS without importing a local CA, follow the optional
DuckDNS instructions below using a separate registered hostname and local token.
Do not configure another independent host to update the first host's hostname.
Pulling Git does not copy accounts, network databases, sender credentials,
DuckDNS tokens or certificates from another computer. Automated email needs
local sender configuration; see [email delivery](email-delivery.md).

## Browser-trusted HTTPS while keeping Sentinel LAN-only

Publicly trusted certificates use a registered hostname. DNS-01 validation proves
ownership with a DNS TXT record; it does not require exposing the portal, port 80,
a public listener, a cloud tunnel, or router port forwarding. The hostname and
certificate issuance are publicly discoverable; the portal's data remains behind
its private LAN listener and account/workspace checks.

One-time setup:

1. Register a free hostname at DuckDNS. Keep its token private.
2. Save the token alone in `.sentinel/shared/https/duckdns-token.txt` on the host.
3. After accepting the Let's Encrypt Subscriber Agreement, create
   `.sentinel/shared/config/public-https.json`:

```json
{
  "hostname": "your-registered-name.duckdns.org",
  "tokenFile": "../https/duckdns-token.txt",
  "acceptACMETerms": true
}
```

Continue using `.\start.cmd` or `.\start.cmd --demo-seed`. The launcher updates
DuckDNS explicitly to the detected private IPv4 address, obtains/validates a real
Let's Encrypt certificate, checks that local DNS resolves only to that address,
and opens `https://your-registered-name.duckdns.org:8443`. It does not publish or
serve Sentinel on the public internet. Use the hostname URL; an IP URL will not
match a domain certificate. No local CA installation is needed for this mode.

Certificates, account key and server key remain in ignored `.sentinel/shared/https/certificates/`.
The token stays in its file and is not placed in process arguments, reports or
logs. Initial setup/issuance requires internet access. The launcher's certificate
worker checks DNS/certificate maintenance every five minutes, renews with fourteen
days remaining, and the running portal loads renewed PEMs without restarting.
A changed LAN address still requires restarting the launcher to rebind its listener.
Both real and demo modes use this host-level certificate setup, while their
accounts, network records and email settings remain separate.

If a router blocks public DNS records that point to private IPs (DNS rebinding
protection), add an exception for this exact hostname in local DNS/router settings.
Do not disable certificate verification. Remove a stale DuckDNS AAAA record if it
points outside the LAN. The launcher refuses a DNS result that would send browser
traffic to a different/private-old/public address. If setup fails, it reports the
failure and does not silently replace browser-trusted mode with a local CA.

Stop with Ctrl+C as usual; the launcher also stops its certificate worker. Deleting
the hostname configuration restores local-certificate mode on the next launch.
Do not delete certificate/account files to force repeated issuance; CA rate limits
apply. Keep DuckDNS credentials and CA account backups private.

References: [DuckDNS API](https://www.duckdns.org/spec.jsp),
[Let's Encrypt DNS-01](https://letsencrypt.org/docs/challenge-types/#dns-01-challenge),
[Go ACME client](https://pkg.go.dev/golang.org/x/crypto/acme).

### Sharing a workspace

Workspace access separates **Share a link** from **Invite by email**. Creating a
private link requires no recipient email. It expires after 48 hours and grants
investigator access to the first signed-in person (or new account) who accepts it;
it can be used once. Share it only with the intended investigator. An emailed
invitation remains restricted to the named account. Owners can see current members
and pending invitations, remove investigator access, and revoke pending links.
Only owners can read these access lists or manage sharing. Workspace naming and
collector credentials are grouped under **Advanced workspace settings**.

The report form can automatically create and include a single-use private invitation
when the manager selects **Include a workspace invitation** and sends the report.
The attachment alone does not grant membership. Accepting an invitation preserves
the recipient's own network and adds the shared workspace to the selector.

Workspace access opens in a separate side panel over the active page. Its own
scrolling does not push dashboard content down or change page scroll history.
Close the panel or press Escape to return to the same page and keyboard focus.
On phones the panel uses the full screen. Collection continues while it is open.

Settings shows collection status and saved-history information, owner network reset
controls, and email preferences. Developer telemetry, service/HTTP settings,
collection schedules and storage implementation details are not website features.
The Diagnostics shortcut and Advanced diagnostics section have been removed from
the app. Developer troubleshooting remains in the operator tools and source code.
