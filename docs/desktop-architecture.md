# Sentinel desktop app and shared server

Sentinel now has two separate launch paths. The **shared server** runs on one
administrator-controlled computer. Each user installs the **Sentinel desktop app**,
which opens Sentinel in its own window and runs that computer's collector.
The existing combined `start.cmd` launcher remains available for the older setup.

| Component | Runs on | Responsibilities |
| --- | --- | --- |
| Shared server | Administrator's computer | Accounts, sessions, invitations, password recovery, workspace permissions, synchronized network data, automated email and AI explanations |
| Desktop app | Each user's computer | Sentinel interface, local capture/analysis, local history, and HTTPS API communication with the server |
| Collector inside the app | The monitored computer | Packet capture or simulation, discovery, learning, detection and durable outbound synchronization |

The app uses the shared server's existing same-origin API and sessions for online
accounts and collaboration. It also bundles its own interface and local analysis
engine for guest mode. It does not launch an account server or open a browser tab.
Sign-in and shared workspaces require a reachable server; the local guest workspace does not.
While in guest mode, the desktop checks server availability in the background.
When the server becomes reachable, a green banner offers Sign in. It does not
redirect, stop local collection or upload guest history automatically.
After pairing, collection can continue locally through a temporary connection loss;
the existing durable synchronization queue sends saved metadata when connectivity returns.

## Administrator: start the shared server

1. Install Go and Node.js as listed in the [Windows setup guide](windows-setup.md).
   Wireshark/Npcap is not required on a server that does not collect traffic.
2. For real users, run this from the repository root:

   ```powershell
   .\start-server.cmd
   ```

   For an isolated clinic demonstration, use:

   ```powershell
   .\start-server.cmd --demo-seed
   ```

3. If email, AI or trusted HTTPS configuration is missing, a **Server setup**
   page opens automatically on this server computer. Complete Email, AI, HTTPS
   and Review, then choose **Save and start server**. This is an operator-only,
   loopback setup page, separate from the desktop app. Keep the terminal open.
   Existing configuration is reused and secrets are never prefilled in the page.
   See the [server setup guide](server-setup.md) for external account steps and fixes.
4. The server saves its desktop deployment profile automatically in
   `.sentinel/shared/config/desktop-client.json`. Build and distribute the desktop
   installer using that profile; users do not enter server settings.
   Keep the terminal running. Ctrl+C stops the server. This launcher does not
   start a collector, select a capture adapter, or pair a local owner workspace.
5. To reopen server configuration later, stop the server and run
   `.\start-server.cmd --setup`. The wizard does not belong in the desktop app.
   SMTP credentials, DuckDNS tokens and server TLS private keys stay on the server.
   Desktop users never enter or receive them.

The launcher automatically detects its active private LAN IPv4 address. It binds
the LAN listener to that private address, not `0.0.0.0` or a public IP. It retains
a loopback listener for internal readiness checks. Do not add router port
forwarding, a public tunnel or an internet-facing firewall rule during this phase.
Allow TCP 8443 only from the intended private LAN through the host's firewall.

For browser-trusted LAN HTTPS, follow the existing
[DuckDNS and Let's Encrypt setup](windows-setup.md#4-set-up-browser-trusted-https-on-the-private-lan).
The hostname resolves to the detected private IP. Each independent administrator
uses their own hostname and token. Do not run competing updaters for one name.

The older combined launcher can also use a local CA. Each desktop computer must trust
that CA before connecting; TLS validation is never bypassed. Copy only the public
CA `.crt`, never the server's certificate key or CA private key.

For the demo server, account passwords are generated in
`.sentinel/demo/portal/demo-accounts.json`. John Manager and Bob IT have separate
owner workspaces. The server seeds accounts only; traffic starts in the desktop app.
Real and demo server databases and email preferences remain separate.

## User: install and connect the desktop app

1. From a repository checkout, run `.\build-desktop.cmd` in the root and open
   `desktop/dist/Sentinel Setup 0.1.0.exe`. Building requires Go and Node.js; see
   [Windows prerequisites](windows-setup.md). If you already have the setup file,
   just run it. Install for your
   Windows account and open **Sentinel** from Start or its shortcut.
   Running the installed app does not require Go, Node.js, Git, the source repository
   or a server launcher.
2. In **Sentinel Setup > Check requirements**, existing Wireshark/Npcap capture
   support is checked automatically. If missing, choose **Get Wireshark + Npcap**,
   download the Windows installer from the official site, then choose **Run
   downloaded installer** in Sentinel Setup. Keep Wireshark's default location,
   include Npcap, and complete its license/administrator prompts. Choose **Check
   again** afterward. If only the driver is missing, use **Get Npcap driver only**.
   Sentinel verifies a selected installer's publisher signature before launching it.
   It does not silently bundle or install the free Npcap driver.
   You may explicitly choose **Set up live capture later**; saved data and simulation
   remain usable, but real packet capture is unavailable until setup is completed.
   Windows 10/11 x64 and built-in Windows PowerShell are required; the app runtime
   and Go collector are bundled. Go, Node.js, Git, and build commands are not user
   prerequisites. Capture still requires an accessible active network adapter.
3. Open Sentinel. It connects to the administrator's server automatically and
   opens sign-in. There is no server-address field or collection-mode selector.
   The server determines whether this deployment uses real or simulated collection.
4. Create an account or sign in. The app automatically pairs and starts its local
   collector for **your owner workspace**, then restores your selected view.
   No copied setup key, manually pasted collector credential or extra command is needed.
5. Use **Workspace access** to invite IT. An investigator can view evidence, comment
   and record outcomes in the shared workspace. Selecting that workspace does not
   move the investigator's local collector into it. To remove shared access, select
   that investigator workspace, open **Workspace access > Leave workspace**, and
   confirm. Sentinel returns to your own network. Shared data and investigation
   history remain with the owner; you need an invitation to join again.
   Workspace settings let owners rename their network; collector credentials are
   managed automatically by the desktop app.

Signing out does not stop the collector while the app remains open. Quitting the
app stops its collector and capture child process. Reopening the app resumes the
previously connected local collection, even before signing in again. Use
**Sentinel > Stop local collection** to explicitly stop and disable that automatic
resume. The next successful sign-in to an owner workspace reconnects it.

One app process collects for its active owner account at a time. Signing into a
different account switches to that account's separate local collection. The
previous account's history remains separate. A second installation cannot silently
take over an already paired workspace; restore its saved local profile instead.
If the installation's source database is lost, collector replacement requires an
explicit operator recovery/migration of that workspace's source, rather than
silently importing unrelated or empty history.

Server configuration belongs to the administrator. If the server is unavailable,
the app displays a short connection message and **Try again**; it never asks the
user to configure a server. **Sentinel > Reconnect** retries the managed connection.
The live and demo servers use separate data and accounts.

## Guest mode: local monitoring without an account

Choose **Continue as guest** from sign-in or the unavailable-server screen. Guest
mode provides this computer's dashboard, devices, traffic map, discovery, baseline
learning/approval, findings, local investigation reviews, network reset and report
exports. No account, account server or server pairing is created. Local settings
and history persist across app restarts in `%APPDATA%\Sentinel\guest\<mode>\`.

The guest API binds only to an ephemeral loopback port and requires a fresh
per-run capability held by the native app. That local API is not a shared Sentinel
server and exposes no account or invitation routes. Its credential never appears
in the URL or on disk, and guest data is never automatically uploaded on sign-in.

The guest toolbar explains that workspace sharing, email delivery and account
management require sign-in. Attempting to sign in while the server is unavailable
shows a message and keeps the local workspace open. Guest mode is available even
when the shared server is online. **Sentinel > Use guest mode** also opens it.

Real packet capture still requires Wireshark/Npcap and capture permissions. If
capture cannot start, the app opens saved guest history with a clear capture
warning instead of blocking access or substituting simulated traffic. A demo
deployment uses explicitly labeled simulated traffic and a separate guest database.
Quitting the app stops its guest collector; reopening restores the selected guest
workspace. Account workspaces and guest histories remain separate.

## Invitations and password recovery

Invitations remain actions between the manager and IT. An email recipient can
open the HTTPS invitation page and choose **Open in Sentinel desktop app**.
The installed app accepts only invitation/reset links for its configured server.
Alternatively, paste a private invitation into **Workspace access > Join another
workspace** inside the app. A `?workspace=` navigation link does not grant access.

Password reset pages also offer **Open in Sentinel desktop app**. Reset links are
single use and expire in 30 minutes. After reset, sign in with the new password.
Existing sessions are revoked; collector credentials remain independent of browser
sessions. Recovery emails go to the account's real sign-in inbox, not its editable
report Reply-To address. Fictional demo inboxes cannot receive email.

Closing/revoking access to a workspace prevents its collector from submitting more
data. Deleting an account inside the desktop app also stops its local collector.
Already saved local databases and captures are retained on disk.

## Local data and security boundaries

### Move an existing combined installation into the desktop app

Stop the old `start.cmd` launcher, then start `start-server.cmd` on the server
computer using its existing mode/data directory. Install/open the desktop app on
the original monitoring computer, connect to that server, and sign into the
existing owner account. If it says the workspace already has a collector, choose
**Sentinel > Import existing local collection…** and select the old
`.sentinel/live` folder (or `.sentinel/demo` for the demo).

The app verifies the old credential against the signed-in owner's workspace,
then copies the stopped source database and its SQLite sidecars into that account's
desktop profile. It does not overwrite existing client data, reassign another
account's collection, delete the old files or import server credentials. Raw packet
captures remain in the original folder. Keep it until you have verified the new
app resumes synchronization. Never run the old collector and the imported copy
at the same time; both are the same source identity.

### Storage

On Windows, the app stores its profile under `%APPDATA%\Sentinel\`:

| File/directory | Contents |
| --- | --- |
| `connection.json` | HTTPS server address, collection mode and last active collection identity |
| `collector-credentials.json` | Collector credentials encrypted by the operating system; not plaintext JSON |
| `collections/<identity>/collector.db` | Local source data and durable synchronization state |
| `collections/<identity>/captures/` | Local capture files |
| `collections/<identity>/collector.log` | Collector diagnostics |
| Chromium profile/session directories | App sign-in sessions and browser storage |

Collection identities include server, account, workspace and live/demo mode.
Changing one cannot load another collection's database. Collector credentials
are passed privately over stdin to the bundled collector, not in process arguments
or plaintext credential files. Remote page code has no Node.js access. A small,
validated bridge permits only app connection/status/stop operations, and resolves
the owner from the authenticated server session rather than trusting a workspace
ID supplied by page code. External pages cannot navigate the privileged app window.

The server stores accounts and synchronized copies under the existing
`.sentinel/live/portal/` or `.sentinel/demo/portal/` directories. It does not need
the client's raw packet captures. Do not copy the server's entire `.sentinel`
directory into a client installation. See [the file map](local-files.md).

## Developer: reproduce the build

From PowerShell in the repository root:

```powershell
.\build-desktop.cmd
```

The installer is written to `desktop/dist/Sentinel Setup 0.1.0.exe`.
`desktop/dist/win-unpacked/Sentinel.exe` is the unpacked application; distribute
the installer or the complete unpacked directory, not that executable alone.
Build output, dependencies and bundled Go binaries are ignored by Git. The build
does not publish or upload an installer. The generated installer is unsigned;
code signing and release distribution still need configuring before public release.

For development, run `npm run prepare:collector` then `npm start` inside `desktop`.
The build includes only the non-secret server URL and mode from the administrator's
deployment profile in `desktop/resources/deployment.json`. It never includes TLS
private keys, DNS tokens or email credentials. If no generated deployment profile
exists, the build uses the existing configured HTTPS hostname and port, or the
detected private LAN address. Start the intended server before building when using
a different host or demo deployment. An administrator can set
`SENTINEL_CLIENT_CONFIG` to another deployment-profile JSON file when building;
this is a build setting, not a desktop-user option.
The build command reuses dependencies only when package manifests, lockfiles,
Node major version, platform, architecture, installed lockfile, and required tools
match its previous successful install. Otherwise it runs `npm ci`; `--reinstall`
forces this step. It always rebuilds the current frontend and collector by default.

Every build recompiles the current frontend and collector before packaging the
compressed installer for distribution. No automatic updater is configured, so
unused differential block maps are disabled. There are no native Node dependencies
to rebuild; the Go collector is compiled separately. Generated frontend resources
are replaced each build so old hashed bundles do not accumulate in the installer.

`npm ci` installs the pinned Electron runtime through the package's postinstall.
The signed-in frontend is served by the separately running server; guest mode
uses the frontend bundled by the desktop build. Rebuild both the server frontend
and desktop installer when changing shared UI code.

Checks:

```powershell
go test ./internal/portal ./cmd/sentinel-collector ./cmd/sentinel-portal
node --test desktop/test/config.test.cjs scripts/start-desktop.test.mjs
node scripts/check-desktop-client.mjs
node scripts/check-guest-client.mjs
```

The native check requires an existing trusted LAN hostname/certificate. It starts
a separate temporary HTTPS server, generates test-only demo accounts, opens the
actual Electron app, verifies automatic server connection with no setup fields,
then tests sign-in/pairing/synchronization/sign-out,
and saves a screenshot under `.sentinel/shared/checks/desktop-client-*/client/`.
It uses simulated traffic, does not send email or change DNS, and leaves the real
server account databases untouched. Do not run the check against a production account.

## Moving the server to AWS later

The administrator chooses the HTTPS server origin in the deployment configuration;
no address is hardcoded in source code or entered by desktop users. The installer
includes that non-secret managed endpoint. A later public deployment changes
the server's hosting and TLS/DNS configuration. Keeping the same hostname lets
existing apps connect without new user configuration. A different hostname requires
an administrator-issued app/profile update.
The same account/workspace API and desktop collector are used. Migrate the server's
existing account/workspace databases and protect their keys to preserve identity;
starting an empty AWS database is a new installation, not an account migration.
Keeping the same HTTPS hostname and port across deployment also preserves local
collection identities. A different server origin intentionally uses a separate
client profile; plan an explicit client-source migration if changing that origin.

AWS deployment, public firewall rules, rate/abuse protection at the public edge,
code signing and production release operations are not enabled by the LAN launcher.
For now, all desktops and the server must be on the same reachable private network.

## Desktop controls and portable backups

The app shows **Connecting to server** while checking the managed server. If it
cannot connect, choose **Continue as guest** or **Try again**. The guest choice
is not displayed as a temporary screen during a successful connection.

The **Sentinel** menu provides **Start local collection** and **Stop local
collection**. Stop pauses packet capture and discovery; saved guest history
stays viewable. Start resumes collection. A paused guest collection remains
paused after restarting the app. Signing out alone does not stop collection.
Sign in is available inside the app, not in the native menu. Standard keyboard shortcuts
for copying, pasting and editing form fields remain available without an Edit menu.

Under **Data**, choose **Export local backup…** to save a `.sentinelbackup` file.
The app briefly stops its local collector to make a consistent copy, then restores
its previous running or paused state. This exports the active local source history,
not other people's workspaces or a complete shared-server backup. It includes
local observations, identities, baselines, findings and locally stored reviews;
shared account records and centrally stored attributed comments are not included.
Account passwords, collector credentials, browser sessions, email credentials,
DNS tokens, TLS keys, logs and capture files are excluded. Network records can
still contain private addresses and device names, so store backups privately.

Choose **Import local backup…** to select an exported file. Sentinel validates
its contents and asks before replacing local guest history. Imported history
opens in **guest mode with collection paused**. Use **Sentinel > Start local
collection** when ready. Import never rewinds a synchronized account workspace
or uploads restored history to the shared server. Existing guest database files
are retained in a `before-import-*` recovery folder alongside the guest database
under `%APPDATA%\Sentinel\guest\live` or `demo`.

The startup availability screen also checks for server recovery automatically and
offers Sign in when reachable. This screen has no native title or application
menu bar; compact window controls allow moving, minimizing, maximizing and
closing it. Guest and signed-in workspaces keep the normal application menus.

Startup, guest and account views now navigate inside one persistent app window.
Sign in displays loading immediately without replacing or resizing that window.
The deployment uses one browser session; HTTPS account cookies and loopback guest
storage remain separated by origin. The guest capability is injected only into
requests to its exact current loopback origin, never the account server. Guest
network history remains separate and is not uploaded by the sign-in transition.

## Browser pages and installer download

The server's root address is a Windows desktop download page, including URLs with
an old workspace query. It does not mount the monitoring interface in a browser.
Invitation links require sign-in (or account creation), then show a standalone
acceptance screen. Acceptance is explicit and does not open a dashboard. After
acceptance, Open Sentinel launches the desktop app, where the shared workspace
is available in the workspace selector. Password-reset links also remain focused
on account recovery. A normal browser login without an invitation offers Open
Sentinel; it does not fetch a workspace or display network counters.

The launcher publishes the installer matching `desktop/package.json` from
`desktop/dist/Sentinel Setup <version>.exe`. Build it using `npm run dist` in
`desktop` after the server's deployment profile is configured. The page checks
`/downloads/release.json` and downloads through `/downloads/windows`; no runtime
folder is exposed. If the installer has not been built, the page shows an
unavailable state rather than a broken download button. Direct server launches
can choose a file explicitly with `--windows-installer PATH`. Only the selected
`.exe` file is served. No Linux or macOS download is offered.

Guest startup errors now restore the action button and appear inline. On Windows,
collector markers are checked against process identity and creation time, since
a stopped collector PID can be reused by Chrome or another process. A confirmed
stale marker is removed without terminating that process or deleting the database.
Active or unverifiable collector ownership is preserved. If another Sentinel
instance really owns the collection, close it before retrying.

## Capture dependency distribution

The installer links to the [official Wireshark download](https://www.wireshark.org/download.html)
and [Npcap download](https://npcap.com/#download). The free Npcap edition is not
redistributed inside Sentinel; unattended distribution requires appropriate OEM
rights. The vendor installer retains its own license and elevation prompts.
Wireshark's silent installer does not install Npcap, so Sentinel does not use that
path. See [Wireshark installation documentation](https://www.wireshark.org/docs/wsug_html_chunked/ChBuildInstallWinInstall.html)
and [Npcap installation and licensing](https://npcap.com/guide/index.html).

## Build warnings and dependency checks

The project retains Electron and NSIS; the normal package-discovery messages do
not mean application code is missing. The app has no production npm packages to
collect. Unsigned-build messages mean no code-signing certificate is configured;
they are separate from dependency vulnerabilities.

Frontend dependencies are patched within supported version ranges. The desktop
packager pins a patched minimatch through a version-scoped override for affected
7-10 versions, preserving the older API required by legacy glob consumers.
Some upstream build-only packages still emit deprecation notices (inflight, glob,
rimraf, boolean); they are not bundled application dependencies. They should be
revisited with upstream packager upgrades, not hidden or force-upgraded across
incompatible APIs. The unused Squirrel installer script is explicitly denied;
Sentinel builds NSIS, not Squirrel.

Run `npm audit` inside both `frontend` and `desktop` to check current advisories.
An audit result is time-specific, not a guarantee about future vulnerabilities.
Do not use `npm audit fix --force` as a routine build step.
