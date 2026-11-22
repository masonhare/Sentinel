# Shared server setup

This guide is for the person hosting the **shared server**, such as Oleksandr
running an independent installation. Desktop users install Sentinel and monitor
their own computers. They do not configure email, AI keys, DNS or a server.
Manager-to-IT invitations grant workspace access; they are unrelated to server setup.

## Start the setup wizard

1. Install Git, Node.js and the Go version declared in `go.mod`. Follow the
   prerequisites in [Windows setup](windows-setup.md). The server does not need
   Wireshark or Npcap unless it also runs the desktop app for local capture.
2. Clone or pull the repository. In PowerShell, open the Project-Sentinel folder.
3. Run `.\start-server.cmd`. When required email,
   AI or HTTPS configuration is missing, a **Server setup** page opens in your
   browser. If the browser does not open, copy the private setup URL printed in
   the terminal into a browser **on that same server computer**. Keep the terminal open.
4. Complete the four wizard steps. The final button saves the configuration and
   continues certificate verification and server startup in the terminal.
   A saved configuration is not proof that an external provider accepted its credentials.
5. Wait for `Sentinel ready: https://your-hostname.duckdns.org:8443`. Do not close
   the terminal while the shared server is in use. Ctrl+C stops it.

To change server settings later, stop the running server and use:

```powershell
.\start-server.cmd --setup
```

Normal starts reuse saved configuration. The older `start.cmd` combined
development launcher does not automatically run this server-only wizard.
`--check` does not open a wizard or provision services.

## Email: choose the server's sending account

Choose a Gmail sender you control for this server. Saved app passwords stay
private on the host and are not copied by Git or included in desktop installers.
A fresh installation needs its own sender configuration.

1. Sign in to a Gmail account you control.
2. Enable [Google 2-Step Verification](https://myaccount.google.com/security).
3. Create an app password named Sentinel at
   [Google App Passwords](https://myaccount.google.com/apppasswords).
4. Enter the Gmail address and app password in the wizard. Do not enter your
   regular Google password. Save the sender.

Google restricts app passwords on some organizational and protected accounts;
see [Google's app password guide](https://support.google.com/accounts/answer/185833).
The existing sender implementation uses Gmail SMTP with encrypted transport.
Managers choose their recipients and reply address; they cannot change this sender.
Saving provisions encrypted credentials locally and does not send a test message.
After startup, use the application's email test with a real inbox you control to
check delivery. Demo sign-in addresses do not provide real mailboxes.

## AI: provision the server's explanation provider

1. Create a Gemini API key in [Google AI Studio](https://aistudio.google.com/apikey).
2. Paste only that key into the AI step and choose **Save API key**.
3. Sentinel supplies the Gemini connection and `gemini-3.5-flash-lite` model from
   the existing project configuration automatically. No endpoint or model entry
   is needed. The encrypted key is reused on subsequent launches.

If a server already has a custom provider configured, replacing its key preserves
that provider and model. Advanced operator environment overrides remain supported;
these details are not fields in the normal setup wizard.

Signed-in users request explanations through the shared server. Guest mode
shows a sign-in prompt and its local API rejects explanation requests. AI does
not change detection rules or risk scores. Recorded evidence is sent to the
configured provider only when an explanation is requested. A provider error can
produce a clearly identified template fallback rather than AI output.

Saving validates configuration format, not billing, model availability or API
authorization. If an explanation reports an authentication, quota or model error,
fix that provider account or reopen server setup. Operator environment variables
`SENTINEL_LLM_API_KEY`, `SENTINEL_LLM_ENDPOINT`, `SENTINEL_LLM_MODEL` and
`SENTINEL_LLM_TIMEOUT` override the corresponding saved values.

## HTTPS: register your server's own hostname

1. Connect the server computer to its private LAN.
2. Sign in at [DuckDNS](https://www.duckdns.org), register an unused hostname and
   copy the complete `your-name.duckdns.org` name plus your account token.
   An independent server must use its own hostname. Do not reuse another
   installation's hostname or run two updaters for one name.
3. Enter the hostname and token in the wizard. Accept the linked Let's Encrypt
   Subscriber Agreement if you agree, then save.
4. On startup, Sentinel detects the private LAN IPv4 address, explicitly updates
   DNS to that address, and obtains a certificate using DNS verification.
   Subsequent launches reuse and renew its certificate. No port forwarding is needed.

The hostname and certificate are public records; the application remains bound
to the private LAN. Certificate issuance uses
[DNS-01 validation](https://letsencrypt.org/docs/challenge-types/#dns-01-challenge).
The DuckDNS updater explicitly supplies the private address rather than relying
on DuckDNS's [public-IP autodetection](https://www.duckdns.org/spec.jsp).

Allow outbound HTTPS and DNS from the server. Allow inbound TCP 8443 only from
the intended private network in Windows Firewall. Do not add a public tunnel or
router port forwarding. Clients must be on the same reachable LAN. If DNS does
not resolve to the private address, allow time for propagation and check the
router's DNS rebinding protection. The launcher stops before exposing an
incorrectly resolved server. Keep the terminal output to identify the failed step;
fix the issue and run the server command again. Saved settings are retained.

## Give users the desktop app

After the server reports ready, build the installer on that server computer:

```powershell
Push-Location desktop
try { npm ci; npm run dist } finally { Pop-Location }
```

The build includes the server's non-secret deployment address automatically.
Distribute the generated installer from `desktop/dist` to LAN users. Accounts,
private keys, mail credentials, DNS tokens and AI keys are not packaged.
Users sign in through the app. Their local collector belongs to their own
workspace; invitations let them investigate another manager's workspace.

## Private files and recovery

| Location | Purpose |
| --- | --- |
| `.sentinel/shared/email/sender.json` and `sender.key` | Encrypted Gmail sender credential and its local key |
| `.sentinel/shared/server/ai.json` and `ai.key` | AI provider settings, encrypted API key and local encryption key |
| `.sentinel/shared/config/public-https.json` | Hostname, agreement choice and private token-file path |
| `.sentinel/shared/https/duckdns-token.txt` | DuckDNS account token entered in the wizard |
| `.sentinel/shared/https/certificates/` | Certificate, private key and renewal state |
| `.sentinel/shared/config/desktop-client.json` | Non-secret endpoint included in new desktop builds |

`.sentinel` is ignored by Git. Keep its credentials and encryption keys private;
they must remain together when backing up the server. The wizard preserves
account databases and network history. It never shows saved secrets in form
fields or returns them in its status responses. Its temporary setup listener is
loopback-only and closes after finishing. The private setup URL grants access to
that setup session: do not share it or run two server setup processes together.
