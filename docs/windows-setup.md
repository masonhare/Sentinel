# Windows setup: monitoring, email and trusted LAN HTTPS

Use this guide after cloning or pulling the current project. Commands below run
in **PowerShell from the Project-Sentinel folder**, unless another location is
specified. Replace example values with your own values; do not include angle
brackets. Setup is performed once by the person running the host computer.
Managers use the website afterward.

## What this guide sets up

This guide is for Oleksandr or another project teammate installing and running
their own copy of Sentinel. It covers prerequisites, real and demo launches,
automated email, and browser-trusted HTTPS on their private LAN.

**The original host already has `sentinelnet.noreply@gmail.com` configured as
the automated sender and `sent1nel.duckdns.org` configured for trusted HTTPS.**
Ordinary restarts on that host reuse both. Do not redo its setup just to launch.
These are private local settings, not repository defaults copied by Git. A fresh
clone on another computer receives neither the email credential nor the DuckDNS
token, certificates, accounts or network records.

For the new installation, choose an email path in section 3 and an HTTPS path in
section 4. Monitoring works without automated email. DuckDNS is optional, but
it is the supported path to browser-trusted HTTPS without installing a local CA.

## 1. Install tools and prepare the project

1. Install [Git for Windows](https://git-scm.com/downloads/win) if you need to clone
   the repository. Clone the repository shared by the project team, or update your
   existing checkout to the agreed branch. Keep any local work before updating.
2. Install [Go](https://go.dev/dl/), version 1.26 as declared in `go.mod`.
3. Install [Node.js](https://nodejs.org/en/download), version 20.19+ or 22.12+
   (Node 24 is also supported). Include npm.
4. For **real capture**, install [Wireshark](https://www.wireshark.org/download.html)
   and include its Npcap capture driver. The normal location is
   `C:\Program Files\Wireshark\dumpcap.exe`. The simulated demo does not need
   Wireshark/Npcap.
5. Close and reopen PowerShell so installed tools are on PATH. Open your project
   folder in that terminal and verify:

   ```powershell
   go version
   node --version
   npm --version
   ```

6. Prepare the frontend once while online, especially before using the offline demo:

   ```powershell
   Push-Location frontend
   try { npm ci } finally { Pop-Location }
   ```

Initial builds may also download Go dependencies. Have internet access for the
first launch, Gmail delivery, and certificate issuance/renewal.

## 2. Launch and sign in

Choose one command; run one mode at a time because they use the same browser port:

```powershell
.\start.cmd
```

Or, for synthetic clinic traffic without capturing the real network:

```powershell
.\start.cmd --demo-seed
```

The launcher builds and starts the website, account portal and collector together.
Wait for **Sentinel ready**, then use the exact URL printed there. Keep the launch
terminal open. Ctrl+C stops the services; signing out of the website does not.
On a fresh host without DuckDNS configuration, the LAN URL uses a generated local
certificate and will warn until you complete one of the HTTPS options in section 4.

For real mode, create an account with your name, email and password. Registration
does not require an operator setup key. The launcher connects the local collector
to your owner workspace automatically; no extra collector command is needed.
For the demo, use the generated John Manager (`john@clinic.com`) and Bob IT
(`tech@clinic.test`) passwords in `.sentinel/demo/portal/demo-accounts.json`.
These sign-in addresses are not real email inboxes. Password changes made later
are not written back into that initial-password file.

The collector sees traffic available to its capture interface. Running on an
ordinary Wi-Fi computer does not guarantee visibility into every other device's
traffic. Active discovery can find quiet devices, but discovery alone does not
provide traffic history for baseline learning.

## 3. Configure automated email once on this host

Managers can edit their work inbox, IT recipients and notification preferences.
They cannot change the service's sending account or SMTP credential in the website.
The operator sets those locally. Both live and demo modes use the same host sender;
their recipients and notification preferences remain separate.

Stop Sentinel before provisioning or changing the sender, then restart afterward.
The supported setup below uses **Gmail SMTP on port 587 with STARTTLS**. This
helper does not configure Outlook, arbitrary SMTP providers or custom-domain
Google Workspace accounts.

### A. Keep using the existing Sentinel mailbox

On the original configured computer, skip provisioning. Launch and proceed to
manager preferences below.

On Oleksandr's independent computer, the mailbox owner must authorize using
`sentinelnet.noreply@gmail.com`. The owner signs into that Google account and
generates a **separate app password for Oleksandr's Sentinel installation**, then
shares that app password privately. No normal Gmail sign-in password or entire
`.sentinel` folder should be transferred. A separate app password can be revoked
later without replacing the original installation's credential.

For the Google steps, see path B below, but perform them in the existing Sentinel
mailbox. In the provisioning command, keep the sender address exactly
`sentinelnet.noreply@gmail.com`.

### B. Use his own automated Gmail sender

1. Create or choose a Gmail account that he controls for automated sending.
2. Sign into **that account** at [Google Account security](https://myaccount.google.com/security).
3. Enable [2-Step Verification](https://support.google.com/accounts/answer/185839).
4. Open [App passwords](https://myaccount.google.com/apppasswords). Create an app
   password named for this Sentinel installation. Copy the generated app password
   for the secure prompt below. If App passwords is unavailable, check the account
   restrictions in [Google's instructions](https://support.google.com/accounts/answer/185833);
   a normal sign-in password is not a substitute.
5. Change `$senderAddress` in the command below to that Gmail address.

### Save the selected sender securely

Run this from the project root. It prompts without displaying the app password
or recording it in the command text. For path B, replace only the sender address:

```powershell
$senderAddress = "sentinelnet.noreply@gmail.com"
$senderSecret = Read-Host "App password for $senderAddress" -AsSecureString
try {
    $env:SENTINEL_SENDER_APP_PASSWORD = [Net.NetworkCredential]::new("", $senderSecret).Password
    go run ./cmd/sentinel-email-setup --sender $senderAddress
    if ($LASTEXITCODE -ne 0) { throw "Sender setup failed" }
} finally {
    Remove-Item Env:SENTINEL_SENDER_APP_PASSWORD -ErrorAction SilentlyContinue
    Remove-Item Env:SENTINEL_SENDER_ADDRESS -ErrorAction SilentlyContinue
    Remove-Variable senderSecret -ErrorAction SilentlyContinue
}
```

Expect `Sentinel service sender configured: true`. The helper encrypts the
credential under `.sentinel/shared/email/`. It does not contact Gmail or send a
message, so the test below is still required. On future launches the sender is
loaded automatically; do not repeat these commands for ordinary restarts. Setting
an environment variable and running `start.cmd` alone does not provision it.

Changing the sender requires that mailbox's new app password. Run the same helper
with its address and credential. Previously queued messages with a different
sender are not silently sent under the replacement identity; request fresh emails.
To rotate an app password, use the same address and a new app password, restart,
test, and revoke the superseded credential in Google. Google also revokes app
passwords when the Google account password changes.

### Manager preferences and delivery test

1. Launch the chosen mode and sign in as the workspace owner.
2. Open **Settings > Email alerts & IT reports > Set up email** (or **Edit email setup**).
3. Enter the manager's real work inbox and the real IT inbox for receiving reports.
   Use actual inboxes you control, including in demo mode. Check the names shown
   in emails. The manager's work inbox becomes Reply-To.
4. Save, then select **Send test email**. Check the manager's inbox and spam folder.
   Inspect **Email activity** if it does not arrive. Provider acceptance is not
   proof of inbox placement.
5. Enable the desired alert, summary and report options, then save again.
6. When sending a report, select **Include a workspace invitation** if the recipient
   also needs investigator access. Sentinel creates and adds the invitation;
   the report attachment alone grants no access. A private link is single use.

No incoming-email integration is required. IT replies manually in its email app;
Reply-To routes the reply to the manager's inbox. Sentinel does not import replies.
See [email delivery](email-delivery.md) and the [clinic walkthrough](demo-script.md).

## 4. Set up browser-trusted HTTPS on the private LAN

### Recommended: separate DuckDNS hostname and Let's Encrypt certificate

This setup proves hostname ownership through DNS, not an incoming internet
connection. [Let's Encrypt DNS-01](https://letsencrypt.org/docs/challenge-types/#dns-01-challenge)
supports servers that are not exposed publicly. The hostname and certificate
issuance are public; application access still requires LAN reachability and sign-in.

**Use a different hostname for each independent Sentinel host.** The original
`sent1nel.duckdns.org` belongs to the original running installation. Configuring
another computer to update it would redirect that name between computers.

1. Stop Sentinel with Ctrl+C.
2. Sign in at [DuckDNS](https://www.duckdns.org/) and register an available subdomain.
   For example, if you register `my-clinic-sentinel`, the full hostname is
   `my-clinic-sentinel.duckdns.org`. Choose your own available name.
3. Copy your DuckDNS account token privately. The dashboard may initially show
   your public internet IP; Sentinel will replace the hostname's IPv4 record with
   its detected **private LAN IP**. Do not install a competing DuckDNS updater
   on the router or computer for this hostname. Do not configure an IPv6 record
   for it; a stale AAAA record can make validation fail.
4. From the project root, create the directories and open the token file:

   ```powershell
   New-Item -ItemType Directory -Force .sentinel/shared/config, .sentinel/shared/https | Out-Null
   notepad .sentinel/shared/https/duckdns-token.txt
   ```

   Paste **only the token**, save and close Notepad. No hostname, quotes or JSON
   belongs in this file. Do not paste the token in chat, commits or screenshots.
5. Read the current [Let's Encrypt Subscriber Agreement](https://letsencrypt.org/repository/).
   Continue only if you accept it for this installation.
6. Open the configuration file:

   ```powershell
   notepad .sentinel/shared/config/public-https.json
   ```

   Save the following, replacing the example hostname with the exact one registered
   in step 2. Save as `public-https.json`, not `public-https.json.txt`. Set
   `acceptACMETerms` to `true` only after accepting the agreement:

   ```json
   {
     "hostname": "my-clinic-sentinel.duckdns.org",
     "tokenFile": "../https/duckdns-token.txt",
     "acceptACMETerms": true
   }
   ```

   That token path is relative to the configuration file, so keep it exactly as
   shown when using this directory layout. The token stays outside the JSON file.
7. Connect to the intended private LAN and run `.\start.cmd` or
   `.\start.cmd --demo-seed`. No extra certificate command is needed. The launcher
   detects the LAN IP, updates DNS, verifies ownership and obtains the certificate.
   DNS propagation and first issuance can take time; wait for the final ready URL.
8. Open the **hostname URL** printed by Sentinel, such as
   `https://my-clinic-sentinel.duckdns.org:8443`. Include `https://` and `:8443`.
   Browsing the numeric IP still causes a hostname mismatch with this certificate.
9. Verify the browser reports a valid connection/certificate for that exact
   hostname. On a second device on the same LAN, open the same hostname URL.
   Confirm that the sign-in page opens to check LAN reachability and HTTPS.

No router port forwarding, public tunnel, public listener or incoming port 80/443
is required. Do not add any of these for this setup. If another LAN device cannot
connect, allow the portal's TCP port 8443 through **Windows Defender Firewall for
the trusted Private network only**, restricted to the local subnet. The portal
executable is `.sentinel/shared/bin/sentinel-portal.exe`. Do not disable the firewall.
Guest Wi-Fi/client isolation can also prevent LAN devices from reaching each other.

The certificate worker handles renewal while Sentinel runs, using outbound
internet access and the saved token. Keep the certificate/ACME directory between
launches. Restart the launcher after changing LANs/IPs so it rebinds and updates
DNS. Do not hardcode someone else's private IP in launcher configuration.
See [DuckDNS's API documentation](https://www.duckdns.org/spec.jsp) for its address
and TXT-record behavior.

### Alternative: generated local certificate without DuckDNS

Without `public-https.json`, Sentinel generates a local CA and serves HTTPS on the
detected private IP. To trust it on a Windows client, obtain
`.sentinel/shared/https/local/sentinel-lan-ca.crt` directly from the intended host,
verify its origin, open it, choose **Install Certificate**, choose **Current User**,
then explicitly select **Trusted Root Certification Authorities**. Approve the
certificate installation and reopen the browser. Repeat on each client that needs
trust; other operating systems/browsers may use different trust stores.

Trusting a CA gives that CA authority on the client. Share only the `.crt`, never
`ca.key` or `server.key`. This alternative does not provide a publicly trusted
certificate without client trust installation. Use DuckDNS above to avoid that
per-client setup. Local-only fallback is `http://127.0.0.1:8083` when LAN sharing
is disabled or no suitable private adapter is available; it works only on the host.

## 5. Keep data and private configuration straight

### Password recovery

The sign-in page has **Forgot password?**. Enter the account's sign-in email,
open the emailed link, and choose a new password. The link expires after 30 minutes,
works once, and signs out all sessions after a successful reset. The portal must
be running and reachable on its LAN when the link is opened. Sender configuration
from section 3 and the portal URL from section 4 are required.

Recovery goes only to the account's sign-in address, not its editable report or
Reply-To address. Register with a real inbox you control to use email recovery.
The sample demo accounts (`john@clinic.com` and `tech@clinic.test`) are not real
inboxes; they cannot receive reset links. Use their saved passwords or a fresh
demo as described below. Reset emails use a separate account queue and do not
depend on enabling workspace alerts or audit reports.

### Local files

| Location | Purpose |
| --- | --- |
| `.sentinel/live/` | Real capture, accounts, preferences, collector credentials and logs |
| `.sentinel/demo/` | Separate simulated data, demo accounts, preferences and logs |
| `.sentinel/shared/email/sender.json` and `sender.key` | Shared sender address and encrypted credential; back up together privately |
| `.sentinel/shared/config/public-https.json` | Hostname and relative token-file path |
| `.sentinel/shared/https/duckdns-token.txt` | Private DuckDNS token |
| `.sentinel/shared/https/certificates/` | Issued certificate, private keys and renewal account state |
| `.sentinel/shared/config/desktop-launch.json` | Optional host launcher overrides |

These files are local and ignored by Git. Pulling updates preserves them; it
does not configure another computer. Do not distribute the whole `.sentinel`
folder or commit any private credentials, keys or account/network databases.
Live and demo databases are intentionally separate; their shared sender and TLS
identity are intentional too. See [the complete file map](local-files.md).

For a fresh demo, stop it and run `.\start.cmd --demo-seed --reset-demo`.
This archives the previous demo and creates fresh demo accounts/data; it does
not reset the real installation or shared sender/HTTPS setup. Use Settings to
reset just network data or just email preferences instead. Avoid deleting DB
files manually; SQLite sidecars belong with their database.

## Troubleshooting and completion checks

| Symptom | What to check |
| --- | --- |
| `go`, `node` or `npm` not found | Install the prerequisite and reopen PowerShell. |
| Demo asks for frontend dependencies | Run `npm ci` in `frontend` while online, then launch again. |
| Real collector fails | Confirm Wireshark/Npcap and capture permissions. List adapters with `& "$env:ProgramFiles\Wireshark\dumpcap.exe" -D`; choose one with `.\start.cmd --interface NUMBER`. |
| A service exits during launch | Open the newest mode-specific log directory printed by the launcher under `.sentinel/live/logs/` or `.sentinel/demo/logs/`. Inspect the failed service's log before restarting repeatedly. |
| Port 8443 is occupied | Stop the other Sentinel launch or identify the existing listener; do not run live and demo on the same port simultaneously. |
| Certificate warning with private IP | Complete local CA trust, or configure DuckDNS and use the hostname URL. |
| DuckDNS returns `KO` | Check the exact registered hostname and token; confirm the token belongs to its account. |
| Hostname does not resolve to the LAN address | Wait for DNS propagation; check for a stale AAAA record or competing updater. If the router blocks private DNS answers, add a DNS-rebinding exception for this exact hostname only. Do not disable all DNS protection or TLS verification. |
| HTTPS works on host but not another LAN device | Same LAN, port 8443, Private-profile firewall rule, no guest isolation, DNS resolving to the host's current LAN IP. |
| Sender unavailable | Provision on this host using section 3, then restart. A repository pull does not supply credentials. |
| Gmail authentication fails | Correct sender mailbox and its app password, 2-Step Verification enabled, credential not revoked. Use the helper again to replace it. |
| Mail accepted but not in inbox | Check destination spelling, spam and provider filtering; acceptance does not prove delivery to inbox. |
| Invitation rejected | Use an actual invitation, not a `?workspace=` URL; check expiry/use/revocation and whether a named invite matches the signed-in account. |

Installation is complete when the intended URL opens with the expected trust,
real mode shows a connected collector (or demo devices arrive), and a test email
reaches the configured inbox. Perform email tests only with recipients you intend
to contact. Ordinary daily use then returns to the single launch command from
section 2. To demonstrate the manager inviting IT and collaborating on findings,
continue with the separate [clinic walkthrough](demo-script.md).
