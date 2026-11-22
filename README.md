# Project Sentinel

Sentinel is a Windows desktop app for monitoring network activity, learning normal
traffic patterns, and investigating changes. Each computer runs its own local
collector. One shared server handles accounts, workspace sharing, email, and AI
explanations.

**Start here:** [Server setup guide](docs/server-setup.md) ·
[Desktop installation and architecture](docs/desktop-architecture.md)

## How it works

| Component | Where it runs | What it does |
| --- | --- | --- |
| Sentinel desktop app | Each user's Windows computer | Captures visible traffic, discovers devices, learns baselines, and shows local or shared workspaces. |
| Shared server | One computer running the shared server | Handles sign-in, invitations, synchronized workspace evidence, email, and AI requests. It does not capture traffic. |
| Browser pages | The server's HTTPS address | Provide the Windows download, invitation acceptance, and password recovery. Monitoring runs in the desktop app. |

Users install the app; they do not clone the repository, start their own server,
or type a server address. Their own collector connects automatically after
sign-in. Viewing an invited workspace does not change where their collector sends data.

The current deployment is **private LAN only**. The server detects its private IP
and uses a DuckDNS hostname with trusted HTTPS. Desktops must be able to reach
that LAN; an invitation does not provide internet access. AWS hosting is a later step.

## Host the shared server

On the Windows computer that will host Sentinel:

1. Clone this repository, or pull the latest changes into your existing checkout.
2. Install **Go 1.26** and **Node.js 20.19+ or 22.12+** (Node 24 is supported).
   See [Windows prerequisites](docs/windows-setup.md) for installation details.
3. Open PowerShell in the Project-Sentinel folder and run:

   ```powershell
   .\start-server.cmd
   ```

4. On a fresh installation, the separate **Server setup** page opens automatically
   in a browser **on the server computer**. If it does not open, paste the private
   setup URL printed in the terminal into a browser on that same computer.
   Complete **Email**, **AI**, **HTTPS**, and **Review**, then choose
   **Save and start server**. You need a Gmail sender and app password, a Gemini
   API key, and your own DuckDNS hostname/token. The
   [step-by-step server guide](docs/server-setup.md) covers the external account
   setup as well as the wizard.
5. Wait for **Sentinel ready** in the terminal and keep that terminal open.
   Ctrl+C stops the server. Allow TCP 8443 only from the intended private LAN
   in the server's firewall; no router port forwarding is required.

When running your own server, choose your own sender, AI key, and DuckDNS hostname.
Pulling Git does **not** transfer another installation's private settings.
Desktop users never receive those secrets.

Normal starts reuse the saved configuration. To open or change server setup, stop
the running server, then run this **from the Project-Sentinel folder on the server
computer**, not inside the desktop app:

```powershell
.\start-server.cmd --setup
```

Wireshark/Npcap is required only on computers capturing traffic, not a server-only host.

## Build the Windows installer from source

Run these commands only if you are building Sentinel from this repository.
If you already have Sentinel Setup, skip to **Install and use Sentinel**.

After configuring and starting the intended server, open another PowerShell
terminal in the repository root:

```powershell
Push-Location frontend
npm ci
Pop-Location
Push-Location desktop
npm ci
npm run dist
Pop-Location
```

The build creates `desktop/dist/Sentinel Setup <version>.exe`, including the
server address and collection mode configured during server setup. It includes no server
passwords, databases, email credentials, AI keys, or certificate keys.

### Where to run Sentinel Setup

After the build finishes, open **Project-Sentinel > desktop > dist** in File Explorer.
Run **Sentinel Setup <version>.exe on each Windows computer that will monitor a
network**, including the server computer only if you also want to monitor it.
This installs the desktop app; it is separate from the browser-based server setup.
After installation, launch **Sentinel** from the Start menu or desktop shortcut.

Give users this installer, rather than the repository or `start-server.cmd`.
Restart the server after building or updating it so the
server's root HTTPS page offers the matching Windows download. If no installer
exists, the download page shows that it is unavailable. Builds are local and are
not automatically published. Installers are currently unsigned.

## Install and use Sentinel

The desktop app requires **Windows 10/11 (64-bit)**. Its app runtime and compiled
collector are included. Windows PowerShell is used for live capture; Go, Node.js,
Git, and a separate server installation are not desktop-user requirements.

1. Run **Sentinel Setup <version>.exe**. If you built it from this repository,
   find it in `desktop/dist/`. Otherwise, download it from the running Sentinel
   server's HTTPS home page.
2. The installer's **Check requirements** page checks this computer's capture tools.
   Use **Get Wireshark + Npcap**, then **Run downloaded installer** to run the
   official setup. Keep Wireshark's default location and include Npcap. Return to
   Sentinel Setup and choose **Check again**. Already installed tools are reused.
   Complete the capture tool's setup and approve the Windows permission prompt if asked.
   Sentinel checks the selected installer's publisher signature before launching it.
   If you choose **Set up live capture later**, you can view saved data or use a
   simulated deployment; real capture stays unavailable until the tools are installed.
3. Finish installation, then open **Sentinel** from the Start menu or desktop
   shortcut. Sign in or create an account. Sentinel automatically connects this computer's
   collector to your own workspace. Use **Workspace access** to invite IT or
   select a workspace someone has shared with you.

If the server is unavailable, choose **Continue as guest**. You can still monitor
and investigate your own network using locally saved history. Sharing, email,
account features, and AI require the server and sign-in. Sentinel checks for
server recovery automatically; a failed sign-in explains the problem and offers
**Try again** or **Continue in guest mode**. Guest history remains separate and
is not automatically uploaded when you sign in.

Useful controls:

- **Sentinel > Start/Stop local collection:** pause or resume collection while
  keeping saved guest history available. Quitting the app stops its collector.
- **Data > Export/Import local backup:** save or restore a `.sentinelbackup` file.
  Imports open in guest mode with collection paused; these are not server backups.
- **Settings:** manage active device searches, email recipients, password changes,
  and account deletion. Packet-based discovery continues when active searches are off.
- **Forgot password:** request a single-use reset link at your real account inbox.
  Email invitations require sign-in and explicit acceptance before opening the app.
- **Workspace access > Leave workspace:** remove an investigator workspace from
  your list and return to your own network. The owner's data and saved notes remain;
  you need an invitation to join again. Owners can rename their own workspace here;
  collector credentials are managed automatically.

Capture only covers traffic visible to the selected adapter. Active discovery can
find quiet devices, but it does not create captured traffic history or reveal all
other devices' internet traffic. AI explains recorded evidence; it does not change
the detection algorithm or risk scores.

## Demo and older launchers

For a separate simulated deployment, start the server with:

```powershell
.\start-server.cmd --demo-seed
```

Build the desktop installer for that deployment after its server profile is saved.
Demo and real accounts/data remain separate. Demo passwords are generated in
`.sentinel/demo/portal/demo-accounts.json`; fictional addresses cannot receive real
email. See the [demo walkthrough](docs/demo-script.md).

`.\start.cmd` is the older combined server-and-collector launcher. Use
`.\start-server.cmd` plus the installed desktop app for the current architecture.
Linux, Docker, and edge tools remain documented in the
[deployment guide](docs/deployment.md); there are no Linux or macOS desktop installers.

## Data, development, and guides

Server runtime files are under `.sentinel/live/`, `.sentinel/demo/`, and
`.sentinel/shared/`. Installed desktop data is under `%APPDATA%\Sentinel\`.
These private files are not transferred by Git. See the [local file map](docs/local-files.md)
before moving data or making backups.

| Guide | Covers |
| --- | --- |
| [Server setup](docs/server-setup.md) | Sender email, AI key, DuckDNS/HTTPS, saved configuration, and startup problems. |
| [Desktop app and shared server](docs/desktop-architecture.md) | Installation, build, guest mode, synchronization, portable backups, and security boundaries. |
| [Windows setup](docs/windows-setup.md) | Prerequisites and detailed Windows/LAN setup. |
| [Troubleshooting](docs/troubleshooting.md) | Capture permissions, connectivity, database locks, and email issues. |
| [Email delivery](docs/email-delivery.md) | Alerts, digests, audit reports, and delivery verification. |
| [Advanced configuration](docs/configuration-reference.md) | Environment variables for underlying services and legacy deployment tools. |
| [CLI tools](docs/cli.md) | Import, training, reports, benchmarks, and maintenance commands. |
| [Week 9 task board](docs/kanban/week-9.md) | Completed work, evidence, and remaining acceptance criteria. |

For development checks, run `go test ./...`, then `npm test`, `npm run lint`, and
`npm run build` inside `frontend`. Desktop checks and their prerequisites are
listed in the [desktop guide](docs/desktop-architecture.md#developer-reproduce-the-build).
