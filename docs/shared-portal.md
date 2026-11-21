# Shared account portal (W9-09)

The account portal is an explicit new mode. It provides individual accounts, a
default own-network workspace, targeted investigator invitations, isolated workspace
reads, and append-only investigation history. It starts **no packet capture, subnet
search, simulator, or analysis scheduler**. The existing `start.cmd`, `--demo-seed`
and `--clinic` workflows are unchanged.

Collector pairing, live evidence synchronization and owner learning commands are
described in `docs/collector-portal.md` (W9-10). W9-08 now implements SMTP finding alerts, digests and audit delivery in portal
Settings; controlled real-mailbox workflow acceptance was completed on November 19, 2026. See `docs/email-delivery.md`.
Owners can copy a private invitation link or explicitly queue its delivery through
the workspace SMTP sender. Invitation acceptance remains separate from audit delivery. An empty
workspace correctly says **No collector configured**; its existence is not proof of
capture. This mode does not yet complete the final narrated demo.

## Start and create the first account

From the project directory, with the usual Go, Node.js and installed frontend
dependencies:

```powershell
.\start-portal.cmd
```

Open `http://127.0.0.1:8080` (stop any existing service using that port first).
The launcher builds the website, then runs `cmd/sentinel-portal`. Use a different
listen address/port explicitly if needed:

```powershell
.\start-portal.cmd --listen 127.0.0.1:8083
```

The first run creates a dedicated `.sentinel/live/portal` directory, ignored by Git.
Anyone who can reach this LAN portal can create an account; new accounts receive
only their own empty workspace. Existing workspace data requires an invitation.

1. Choose **Create an account**.
2. Enter your name, email and a password of at least 12 characters.
3. No setup key or invitation is required. Email delivery and verification are
   separate from account creation. If the email is already registered, sign in.
4. The new account receives one empty **My network - Owner** workspace.
5. Open **Workspace access**, rename that workspace **Clinic** if desired, and
   save. Renaming does not create another workspace or change collection.

Passwords use salted PBKDF2-HMAC-SHA256 (600,000 iterations). Sessions last 12 hours,
use HttpOnly/SameSite=Strict cookies, and are revoked at sign-out. Session tokens
are hashed in SQLite; mutation requests require the session CSRF token and a
matching Origin. Login/registration attempts are rate-limited persistently.

## Invite a technician and show both views

1. In Chrome, sign in as manager. In **Workspace access**, enter the technician's
   exact account email. **Create investigator invitation** creates a copyable private
   link. **Create and email invitation** additionally queues an email from the configured
   workspace sender to that exact account address. Check Settings > Email delivery
   history for its actual SMTP outcome. It does not use the separate audit-recipient list.
2. If sending is not configured, the interface explains that the email was not queued
   and still supplies the private link. A demo address without an inbox can use that
   private copied link. Invitations expire in 48 hours and are single-use. Sending an
   audit email does not accept or grant membership.
3. Open Edge on the **same computer**. Open the invitation link there.
4. The invitation preview identifies the offered workspace, exact account email,
   investigator access and expiry. A new technician chooses account creation using the matching email and
   invitation; their own default workspace and clinic membership are created
   together. An existing technician signs in and explicitly accepts the invitation.
5. The technician retains **My network - Owner** and gains **Clinic - Investigator**.
   Their own empty workspace stays selectable without a collector.
6. Place Chrome and Edge side by side. Both use the same portal URL and database,
   with separate cookies/accounts. They are not two servers and do not require two
   command prompts for the two website views.

The investigator can read clinic evidence, request explanations and audit exports,
append attributed comments, and set a review outcome. They cannot invite/revoke
members, rename the clinic or perform owner operations. The owner can revoke an
email's investigator membership and pending invitations through Workspace access.
Requests are checked on the server, not only hidden in the interface. Workspace
membership is checked on each request, including exports and finding history.

The default own workspace uses owner permissions; an invitation grants investigator
permissions only in the invited workspace. These are per-workspace permissions,
not special manager/IT account types. No matching business email domain is required.

## Evidence and investigation history

Each workspace has a separately managed network database under the portal data
directory. Account identities, memberships, sessions, invitations and comments are
stored in `portal.db`. Never point the portal at an unrelated directory of personal
databases or manually rename database files to bypass ownership checks.

Newly created workspaces are empty until a collector is explicitly paired. Existing evidence may be copied
into an explicitly selected empty workspace using the offline import below.

On a finding, **Investigation history** appends comments under the authenticated
account's name and server-recorded UTC time. The author cannot be supplied by the
browser. Each status change appends a separate outcome event. A comment does not
automatically explain/dismiss a finding. Existing typed-name notes remain clearly
marked **Unverified legacy note**. Central outcomes are overlaid on evidence reads
and exported audit reports; the detector's severity and rationale are unchanged.

Both clients poll for saved updates. Switching workspace remounts the network view,
aborts its pending requests and uses account/workspace-specific saved view state.
An unauthorized workspace URL shows an access error, rather than silently displaying
the viewer's own network. Stopping the portal makes it unavailable to both browsers;
signing out a browser does not stop the server or a paired collector. See the W9-10
collector guide for synchronization and independent lifecycle behavior.

An authorized link can include `?workspace=WORKSPACE_ID&finding=FINDING_ID` to open
the exact finding. The server still requires membership in that workspace. Manually
switching workspaces clears the finding from the link rather than opening an
unrelated same-ID finding in the next network.

## Explicit legacy snapshot import

This operation is optional and copies historical data only. It does not connect a
live collector or make subsequent changes to the old database appear in the portal.

1. Create the account and empty workspace first. Its ID appears in the browser URL
   as `?workspace=...`. Record the owner's exact account email.
2. Stop the portal cleanly with Ctrl+C before importing. Stop the old collector too
   if a fixed point-in-time snapshot is required.
3. Run the following with your actual source path, workspace ID and owner email:

```powershell
go run ./cmd/sentinel-portal --import-database ".sentinel/live.db" --workspace "WORKSPACE_ID" --owner-email "OWNER_EMAIL"
```

The command verifies ownership and refuses a nonempty target. SQLite `VACUUM INTO`
creates a consistent snapshot including committed WAL contents; the source is not
modified. If an empty target database already existed, it is retained as
`WORKSPACE_ID.db.before-import`. Existing notes remain unverified legacy content.
Restart the portal and select the workspace to inspect the imported history.

Do not import real home data into the clinic simulation workspace. Keep synthetic
and real sources in separate workspaces. Use a separate `--data-dir` for disposable
testing. No legacy database is imported automatically on login or account creation.

## LAN deployment and recovery

HTTP is restricted to loopback. LAN binding requires a TLS certificate and key:

```powershell
.\start-portal.cmd --listen 192.168.4.26:8080 --tls-cert "CERTIFICATE_PATH" --tls-key "PRIVATE_KEY_PATH"
```

Use a certificate trusted by both clients and valid for the host they visit; do not
bypass browser certificate warnings. Firewall access should be restricted to the
intended private LAN. No router forwarding or public tunnel is opened by this command.
An invitation does not provide access from an external IT office by itself.

For offline local-operator password recovery, stop the portal first, set
`SENTINEL_RECOVERY_PASSWORD` privately in that terminal, then run:

```powershell
go run ./cmd/sentinel-portal --recover-account "ACCOUNT_EMAIL"
Remove-Item Env:SENTINEL_RECOVERY_PASSWORD
```

Recovery changes the password, revokes all account sessions and re-enables a disabled
account. To disable an account instead, run the offline command:

```powershell
go run ./cmd/sentinel-portal --disable-account "ACCOUNT_EMAIL"
```

Use the same `--data-dir` for these operations as the running installation. A
`portal.lock` file prevents another portal process, import or recovery command
using the same data directory simultaneously. After abnormal termination, verify
the portal process is stopped before manually removing its stale lock. Never remove
a lock belonging to a running portal. Back up the dedicated directory with the
portal stopped, including identities and every workspace's database.


## Completion evidence and supported limits

W9-09 is complete as of November 19, 2026. Automated account and workspace checks cover
invitation expiry/reuse/revocation, sessions/recovery/disabled accounts, server-side
permissions, overlapping identifiers, immutable attributed history, concurrent comments,
controlled legacy import, unauthorized deep links and view switching. Invitation email
checks use controlled transport to prove exact-recipient routing, matching-account
acceptance, preservation of the own workspace, and cancellation of revoked/expired
queued invitations. Emailed invitation receipt alone does not add membership.

The user independently verified Android technician access to the invited workspace and
phone-authored comments appearing on the laptop owner view. W9-08 separately verified
actual Gmail delivery and manual IT-to-manager Reply-To. The new invitation-email
button has not been used by the agent to contact any actual recipient.

Initial operator-provisioned accounts are controlled locally, rather than verified by
a public self-service signup service. Targeted invitation possession completes invited
setup for the exact email. Recovery remains an offline operator procedure. Public
hosting, OAuth/SSO, public self-registration and automatic collector installation are
outside this implementation. A private-LAN invitation does not provide external access.

## Account security

Settings > Your account is available to owners and investigators. Change password
requires the current password and a matching new password of at least 12
characters. It replaces the salted password hash and revokes every session,
including the current browser. Sign in again with the new password.

Delete account requires the current password and typing `DELETE MY ACCOUNT`. It
removes the sign-in, sessions and workspace memberships. Owned workspaces close
for everyone; their invitations, collector credentials, email preferences and
queued email records are removed. Comments in other owners' workspaces remain
anonymized as Deleted account. Other users and their workspaces are preserved.

Deletion does not erase network database files, captures, exported reports,
backups or email already sent. Local collection runs independently of sign-in;
stop the launcher to stop it. The old machine pairing remains unusable rather
than automatically exposing saved collection data to a new account. This is
account deletion, not secure disk erasure.

Demo password changes persist. Deleted seeded accounts are not recreated by an
ordinary restart; use the explicit whole-demo reset to restore the original
walkthrough accounts. The demo password file contains initial generated passwords
and does not track later password changes.
