<p align="center">
  <img src="frontend/public/brand/sentinel.png" alt="Sentinel logo" width="112" />
</p>
<h1 align="center">Sentinel</h1>
<p align="center"><strong>Know your network. Understand what changed.</strong></p>
<p align="center">Network monitoring and investigation for Windows.</p>
<p align="center">
  <a href="https://github.com/Andromeda-Skyline/Project-Sentinel/tree/0.1.0"><img src="https://img.shields.io/badge/release-0.1.0-2ea66b" alt="Release 0.1.0" /></a>
  <img src="https://img.shields.io/badge/platform-Windows_10%2F11_x64-0078d4" alt="Windows 10 and 11, 64-bit" />
  <img src="https://img.shields.io/badge/status-preview-8966c5" alt="Preview" />
</p>
<p align="center">
  <a href="#installing">Installing</a> ·
  <a href="#running-the-shared-server">Server setup</a> ·
  <a href="CHANGELOG.md">Changelog</a> ·
  <a href="#documentation">Documentation</a>
</p>

![Sentinel desktop preview with simulated network data](docs/images/sentinel-desktop.png)
<p align="center"><sub>Local guest workspace preview. All network activity shown is simulated.</sub></p>

## Introduction

Sentinel helps you discover devices, understand the traffic visible to your
computer, and investigate changes against learned baselines. Evidence, device
history, findings, and investigation notes stay together in one Windows app.

Each desktop runs its own local collector. A shared Sentinel server provides
accounts, invitations, synchronized workspace evidence, email, and AI explanations.
You can use your own network in guest mode without an account or a reachable server.

> [!NOTE]
> Sentinel currently runs over a private LAN. Desktop computers must be able to
> reach the shared server. Browser pages provide the Windows download, invitation
> acceptance, and password recovery; monitoring runs in the desktop app.

## Features

| Capability | What you can do |
| --- | --- |
| Network visibility | Discover devices and explore recorded activity visible to your computer. |
| Behavioral analysis | Learn traffic baselines, review proposed profiles, and investigate findings. |
| Investigation | Keep evidence, comments, and review outcomes together. |
| Workspace sharing | Invite IT to view your network while keeping each person's own collector separate. |
| Local guest mode | Monitor your own network and use saved history without signing in. |
| Reports and explanations | Send reports and request AI explanations through the shared server. |
| Portable backups | Export local data and restore it into guest mode with collection paused. |

### Monitoring boundaries

Capture covers traffic visible to the selected adapter. Active discovery can find
quiet devices, but it does not reveal all other devices' internet traffic or create
captured history for them. AI explains recorded evidence; it does not change
Sentinel's detection rules or risk scores.

## System requirements

| | Desktop app | Shared server / building from source |
| --- | --- | --- |
| System | Windows 10/11, 64-bit | Windows computer for the current server/setup workflow |
| Runtime | Included in Sentinel Setup | Go 1.26 and Node.js 20.19+ or 22.12+; Node 24 is supported |
| Packet capture | Wireshark capture tool and Npcap; checked during installation | Not needed on a server-only computer |
| Other tools | Built-in Windows PowerShell for live capture | Git to clone/pull the repository |
| Connection | Local access for guest mode; reachable server for account features | Private LAN, plus internet access for provider setup and certificate renewal |

Desktop users do **not** need Go, Node.js, Git, build commands, or their own shared
server installation. Live capture requires access to an active network adapter.
Storage grows with captured activity and retained history; no fixed network-wide
capacity is claimed by this preview.

## Installing

1. If you are using this repository, open PowerShell in the Project-Sentinel folder
   and build the setup file:

   ```powershell
   .\build-desktop.cmd
   ```

   Building requires Go 1.26 and Node.js; see [Windows prerequisites](docs/windows-setup.md).
   These are build tools, not requirements for running the installed app. If you
   already have **Sentinel Setup 0.1.0.exe**, skip this build step.
2. Run **`desktop/dist/Sentinel Setup 0.1.0.exe`**, or open the setup file you received.
3. On **Check requirements**, existing capture tools are reused. If missing, choose
   **Get Wireshark + Npcap**, download the official setup, then choose **Run downloaded
   installer**. Keep the default Wireshark location and include Npcap. Complete its
   setup and Windows permission prompts, return to Sentinel Setup, and choose
   **Check again**. Selected installers must have a valid supported publisher signature.
4. Finish installation and open **Sentinel** from Start or the desktop shortcut.
   Sign in or create an account; your local collector connects to your own workspace
   automatically. The server connection is already included in the app.

Choosing **Set up live capture later** lets you view saved history or use a
simulated deployment. Real packet capture remains unavailable until the capture
tools are installed. Only a Windows desktop installer is currently provided.

### Guest mode and shared access

If the server is unavailable, choose **Continue as guest**. Local monitoring and
history remain available. Sentinel detects server recovery and offers sign-in;
a failed sign-in gives explicit retry/continue options. Sharing, email, account
management, and AI require the server and sign-in. Guest history is separate and
is not automatically uploaded when signing in.

- **Workspace access:** invite IT or switch to a workspace shared with you.
- **Leave workspace:** remove investigator access and return to your own network;
  the owner's data and saved notes remain. Rejoining requires an invitation.
- **Settings:** control active discovery, report recipients, passwords, and account deletion.
- **Sentinel > Start/Stop local collection:** pause or resume collection. Quitting
  stops the local collector; saved guest history stays available while paused.
- **Data > Export/Import local backup:** save a `.sentinelbackup` file or restore
  local history into paused guest mode. This is separate from a shared-server backup.

## Running the shared server

One computer runs the shared server for the desktop apps. Start with the
[server setup guide](docs/server-setup.md) for prerequisites and external account setup.
From PowerShell in the repository root:

```powershell
.\start-server.cmd
```

Missing configuration opens a separate **Server setup** page in a browser on that
same computer. Complete **Email**, **AI**, **HTTPS**, and **Review**, then choose
**Save and start server**. If it does not open, use the private setup URL printed
in the terminal on that computer.

Choose your own Gmail sender/app password, Gemini API key, and DuckDNS hostname/token.
Git does not include another installation's credentials or settings. The server
finds its private LAN IP and provisions trusted HTTPS. Allow TCP 8443 from the
intended private LAN; no public listener or router port forwarding is configured.

Wait for **Sentinel ready** and keep the terminal open. Ctrl+C stops the server.
To change saved settings, stop it and run:

```powershell
.\start-server.cmd --setup
```

The person running the server also hosts its download page and changelog. That
page is for distributing the app; it is not a desktop installation prerequisite.
Desktop users do not need to host a server or set up DuckDNS themselves.

The server does not capture packets. If you also want to monitor that computer,
install and run the desktop app on it.

## Building the desktop app

After configuring and starting the intended server, open another PowerShell
terminal in the repository root:

```powershell
.\build-desktop.cmd
```

The command prepares locked dependencies as needed, rebuilds the app and collector,
and creates **`desktop/dist/Sentinel Setup 0.1.0.exe`**. Later builds reuse unchanged
dependencies. `--reinstall` forces dependency setup again. Every build compiles the
current app and collector before creating the compressed installer.

Run the setup file on each Windows computer that will monitor a network. The
installer includes the configured server connection, but no server databases,
passwords, AI keys, email credentials, or TLS keys. Restart the server after building
so its home page offers the matching download. Builds are not automatically published.

### Versioning and changelog

**0.1.0** is the version of both the desktop app and its installer. The matching
Git tag **`0.1.0`** identifies the release source; the working branch keeps its own
name. The download page displays the same version and grouped change notes.

[Read the 0.1.0 changelog](CHANGELOG.md). Its shared source is
[`cmd/sentinel-portal/release.json`](cmd/sentinel-portal/release.json). Builds verify
that its version/tag match `desktop/package.json`. Earlier 0.1.x labels were internal
development build numbers, not separate documented releases.

## Demo and development

The same installed desktop app connects to either server. For a simulation,
start `.\start-server.cmd --demo-seed`, open Sentinel normally, and sign in with a
demo account. No special desktop launch command or separate installer is needed.
The connected server selects simulated or real collection for signed-in workspaces.
Ordinary guest mode monitors your real network, even when the server is a demo.
Demo passwords are stored locally under
`.sentinel/demo/portal/demo-accounts.json`. Real and demo accounts/data stay separate;
all demo emails are simulated, even when real sender credentials are configured.
View report/test previews in **Settings > Email activity > Demo outbox**.
Full email files, including password-reset links, are saved only on the server
computer under `.sentinel/demo/portal/demo-mail/`. No real inbox is required.
See the [demo guide](docs/demo-script.md).

The older `.\start.cmd` combines server and collector startup. Use the separate
server and installed app for the current architecture. Linux/container/edge tools
remain in the [deployment guide](docs/deployment.md); there are no Linux/macOS desktop installers.

Run `go test ./...` from the root and `npm test`, `npm run lint`, and `npm run build`
inside `frontend`. Desktop and build checks are described in the
[desktop guide](docs/desktop-architecture.md). Contributions should include the
checks relevant to the change; see [code quality](docs/code-quality.md).

## Documentation

| Guide | Contents |
| --- | --- |
| [Server setup](docs/server-setup.md) | Email, AI, DuckDNS/HTTPS, configuration, and startup |
| [Desktop app and architecture](docs/desktop-architecture.md) | Installation, builds, synchronization, backups, and security boundaries |
| [Windows setup](docs/windows-setup.md) | Detailed Windows prerequisites and LAN configuration |
| [Troubleshooting](docs/troubleshooting.md) | Capture, connectivity, database locks, and email |
| [Local file map](docs/local-files.md) | Server data under `.sentinel/` and desktop data under `%APPDATA%\Sentinel\` |
| [Email delivery](docs/email-delivery.md) | Alerts, digests, audit reports, and delivery outcomes |
| [CLI tools](docs/cli.md) | Import, training, reporting, benchmarks, and maintenance |
| [Advanced configuration](docs/configuration-reference.md) | Underlying services and legacy deployment options |
| [Week 9 task board](docs/kanban/COMP-490/week-9.md) | Completed work, checks, and remaining tasks |
