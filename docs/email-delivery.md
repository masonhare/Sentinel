# Shared portal email delivery (W9-08)

For a new host, follow the [complete Windows setup guide](windows-setup.md#3-configure-automated-email-once-on-this-host).
It explains authorizing a new installation to use the existing Sentinel mailbox
or setting up its own Gmail sender. The original host is already configured.

## Configure and verify the sender

Launch Sentinel with `start.cmd` (or `start.cmd --demo-seed` for isolated demo
accounts and data), sign in as the workspace owner, and open **Settings > Email
alerts & IT reports**. Email setup appears below the other Settings sections.

The original host is already configured to send as **sentinelnet.noreply@gmail.com**,
displayed as Sentinel. This remains the default sender. An operator can provision
a different Gmail mailbox locally with `sentinel-email-setup --sender` as described
in the setup guide; managers cannot choose a different sender.
The service operator owns the SMTP connection and app password. Managers cannot
view, replace or remove those credentials, including through the settings API.
Managers enter only their real work email, IT recipients, names and notification
preferences. Replies go to the manager's work email through Reply-To.

The sender is shared by real and demo launches; accounts, recipients, notification
preferences and network data remain separate. Starting a demo does not enable any
automatic email channel or copy real recipient addresses.

### Operator setup and recovery

Normal `start.cmd` and `start.cmd --demo-seed` launches load the encrypted sender
from `.sentinel/shared/email/sender.json` with `.sentinel/shared/email/sender.key`. Both are
private local files ignored by Git. Back them up together. Never distribute them
with the application. A recipient or manager never needs the Gmail app password.

On first setup, Sentinel can migrate the existing encrypted credential for the
exact Sentinel Gmail mailbox from the local real/demo portal database. Other
sending accounts are not imported. To prepare the store without running the
portal or sending mail, use `go run ./cmd/sentinel-email-setup`.

### First-time email setup on another Windows computer

Pulling the repository does not copy the sender credentials. The account owner
must authorize the installation to send as `sentinelnet.noreply@gmail.com` and
provide a separate app password for that mailbox privately. A different account's
app password will not work for that address. To use your own Gmail mailbox, follow
the setup guide and explicitly provision both its sender address and app password.

From the project folder, run this once. It prompts without displaying the password
or placing it in the command itself:

```powershell
$senderSecret = Read-Host "Sentinel Gmail app password" -AsSecureString
try {
    $env:SENTINEL_SENDER_APP_PASSWORD = [Net.NetworkCredential]::new("", $senderSecret).Password
    go run ./cmd/sentinel-email-setup --sender sentinelnet.noreply@gmail.com
    if ($LASTEXITCODE -ne 0) { throw "Sender setup failed" }
} finally {
    Remove-Item Env:SENTINEL_SENDER_APP_PASSWORD -ErrorAction SilentlyContinue
    Remove-Variable senderSecret -ErrorAction SilentlyContinue
}
```

The helper must report `Sentinel service sender configured: true`. It encrypts and
saves the credential in `.sentinel/shared/email/sender.json`, using
`.sentinel/shared/email/sender.key`. Both files belong to this host and must stay
private. The command does not send a test message or verify Gmail authentication.
Use the helper for first-time provisioning; the desktop launcher filters inherited
service environment variables, so setting the variable and running `start.cmd`
alone is not the provisioning procedure.

Then launch normally with `.\start.cmd` or `.\start.cmd --demo-seed`. In Settings,
enter the manager's real work inbox and IT recipients, save, and send a test email.
Real and demo preferences are independent; the saved automated sender works for
both. No repeated credential entry is needed on later launches.

Do not copy someone else's entire `.sentinel` folder: it contains their accounts,
network records, invitation state and private keys. DuckDNS setup is independent
of SMTP email sending. Without sender setup, monitoring still works but email
sending remains unavailable.

For credential rotation, run the same helper with the replacement app password.
Do not put passwords in source files, saved scripts, chat or Jira.
A normal Gmail sign-in password is not an app password:
https://support.google.com/mail/answer/185833

The standalone portal supports `--email-sender-dir` for an operator-controlled
location. If no service credential is available, managers may still save their
preferences, but sending is disabled with an operator-setup message. The service
never falls back to a workspace's sending account.

### Manager setup

Enter your work email and IT support email, then choose important alerts, a
regular summary, and reports to IT. Sentinel reuses the signed-in manager name
and workspace name; expand **Names shown in emails** to change them. The sign-in
address is not assumed to be a working email inbox.

Save and choose **Check it works > Send test email**. Check the manager's inbox and
spam folder. Under **Email activity**, expand **Sent emails** to inspect provider
acceptance; acceptance alone does not prove inbox placement or reading.
Saved preferences collapse on return so the report form is easier to reach.
Resetting preferences clears only this workspace's recipients, options and pending
messages; the shared sender remains configured.

After the test succeeds, independently enable the desired channels. Investigators
and users outside the workspace cannot read sender settings/history or send mail.
An audit recipient need not use the same address as a named investigator account.

## The clinic demonstration

Account recovery mail is independent of these workspace notification settings.
Use **Forgot password?** on the sign-in page to request a single-use, 30-minute
link at the account's sign-in address. Recovery uses the operator-managed sender
and configured portal URL, and revokes all sessions after resetting. It cannot
deliver to the demo's fictional sign-in inboxes. See the
[setup guide](windows-setup.md#password-recovery).

1. Configure a sender, manager test inbox and IT test inbox, all explicitly controlled.
2. Enable immediate emails (High/Critical by default). Produce a qualifying finding
   through the shared detector, rather than changing a badge to force an email.
3. Open the received manager alert: inspect From, To, Reply-To, device, severity,
   rationale, detection time and the authorized workspace/finding link.
4. Investigate and add a question in Sentinel. Open **Ask IT to review a report**, choose Last 24 hours, Last 7 days or
   custom dates, select the IT recipient, and enter the optional question.
5. Review From/To/Reply-To and dates, then confirm. Sentinel generates and queues a
   fixed HTML audit attachment with the existing report generator and attributed
   investigation history. Later comments do not rewrite an already queued attachment.
6. Open the actual IT inbox and attachment. Sign into Sentinel separately as the
   invited technician to add attributed comments/review outcomes. Receiving or
   forwarding email grants no membership; invitations remain separate actions.
7. From the IT mailbox, reply manually in Gmail/Outlook. Reply-To directs that reply
   to the manager's address. Verify it arrives in the manager inbox. Sentinel does
   not import, relay or mark findings resolved from that external email reply.

The source may be visibly simulated while SMTP/application actions are real. Source
webhook/simulated notification badges are distinct from the new email history.

## Policies, schedules and recovery

- Immediate mail starts with newly detected findings after configuration. Existing
  findings are historical, not a notification flood. Meaningful subsequent severity
  increases can qualify. Lower-severity findings remain available for digests.
- Equivalent device/summary/severity events share the configurable cooldown. A
  severity escalation can qualify separately, subject to the hourly email limit.
- Rate-limited, historical/catch-up or disconnected-source findings retain visible
  deferred decisions. They enter the next enabled digest. With digests off they
  remain deferred, not silently reported as delivered or automatically sent later.
- Grouped digests and audits have separate Off/Daily/Weekly schedules. Both use
  explicit UTC hour/day settings. The interface displays the next due time locally.
  Digest grouping uses device, severity and review status, distinguishing findings
  included in a prior accepted digest from new ones. Emails show counts and up to
  three examples per group, at most 100 detailed groups; all findings stay in Sentinel.
- Scheduled audits use their configured lookback and recipients. Manual confirmed
  sends have their own request keys and do not move the recurring next-due time.
  Offline schedules resume with one current report/digest, not a flood of missed runs.
- The portal worker checks every five seconds. SMTP submissions are serial and can
  delay later jobs; this is a small-installation prototype, not a throughput SLA.
  Source collection continues independently. Offline collectors do not erase queued
  reports, saved history or central comments; old evidence is not fresh live activity.
- SMTP settings/password snapshots are saved with each queued message. Changing the
  current configuration does not rewrite previously confirmed queued destinations.
- Outcomes are **queued**, **retry**, **accepted**, **failed**, or **uncertain**.
  Finding-level decisions also include excluded-policy, deferred and cooldown states.
  Email does not overwrite detector risk or the existing webhook delivery fields.
- Explicit temporary SMTP rejections and pre-message connection failures retry with
  30/60/120/240-second backoff, at most five attempts. Permanent rejections stop.
  Unknown acceptance after DATA, or a portal crash during submission, is uncertain
  and is not automatically repeated. Inspect the mailbox before a deliberate new send.
  Stable Message-ID and persisted request keys reduce duplication; exactly-once SMTP
  delivery cannot be guaranteed if the connection fails around acknowledgement.
- Pending mail is capped globally at 200 messages/64 MiB, with individual HTML audits
  at most 4 MiB and MIME messages at most 6 MiB. Size/queue failures are surfaced rather
  than silently dropping a finding. History APIs show the latest 100 records/decisions.
  Delivered history and snapshots stay in the portal database; operators must monitor
  disk use and backups. This task does not provide indefinite storage capacity.

The portal protects SMTP passwords with AES-GCM, bound to the workspace. The local
`email-encryption.key` in the portal data directory is separate from the database.
Passwords are not returned to the browser or included in safe SMTP failure messages.
Back up the key privately with the portal; protect the directory with OS account/file
permissions. An administrator able to read both the key and database can decrypt
credentials. Losing the key requires restoring it or configuring a new credential;
old queued messages cannot silently recover their old password.

## Verification evidence

Automated tests use only controlled local TLS SMTP receivers and injected transport
failures. They cover TLS trust, refusal to authenticate without STARTTLS, rejection,
uncertain acceptance, workspace permissions, secret redaction/binding, thresholds,
cooldown, escalation/rate limits, grouped/deferred outcomes, queue restart/idempotency,
stable MIME snapshots, attributed audit notes and independent manual/recurring sends.
Frontend checks cover StrictMode loading, private password input, audit recipient
confirmation, workspace/CSRF headers, and honest queue-failure feedback.

On November 19, 2026, the owner supplied a Gmail inbox screenshot confirming that
the real Sentinel test email reached the manager mailbox from the configured sender.
This verifies actual inbox receipt for the test-email action. The owner subsequently
provided screenshots confirming real IT audit email receipt in Gmail's Spam folder,
with an HTML attachment and the configured manager reply address in the message.
Gmail's attachment preview displayed source text. Subsequent owner screenshots
confirmed that the downloaded HTML renders as the formatted audit report and an
automatic High finding alert reached the manager Gmail inbox. A final screenshot
confirmed the manually sent IT reply arriving in the manager inbox, completing the
Reply-To workflow. W9-08 is complete as of November 19, 2026, with the documented
limits above. SMTP acceptance does not guarantee inbox placement; the audit initially
arrived in Spam. Gmail HTML preview shows source; the downloaded attachment rendered
correctly in the browser.


## Workspace invitation emails (W9-09 integration)

Workspace access now offers an explicit **Create and email invitation** action alongside
private-link creation. It uses this workspace's SMTP sender/Reply-To and sends only to
the intended Sentinel account email, independently of alert, digest and audit lists.
The invitation names the workspace, inviter, investigator access and 48-hour expiry.
The website previews the intended account/workspace/access before acceptance. A queued
invitation revoked, accepted or expired before submission is recorded as **cancelled**
and is not sent. Already delivered invitations still obey server-side expiry/revocation.

Creating a private link alone does not send email. Audit emails include an invitation
only when the manager explicitly selects that option. If
SMTP configuration/queueing fails, the owner sees the error and retains the private
copyable link. A real inbox is needed for emailed invitations; test account addresses
without inboxes can continue using a privately copied link.

## Optional invitation in a report email

The IT report form includes **Include a workspace invitation** (off by default).
Select it, review the recipient and report summary, then confirm **Send report to
IT**. Sentinel creates a private single-use invitation and includes its acceptance
link in the same report email. No link must be created or pasted manually.
The first signed-in person (or new account) to accept gets investigator access;
the link expires 48 hours after sending is queued. The email inbox can differ from
the account used to accept, including the clinic demo's Bob IT account.

The invitation and outbox entry are committed together. Failed queueing leaves no
orphan invitation, and retrying the same request does not create another link.
Reviewing or editing the form creates neither an invitation nor an email.
Pending invitations remain visible and revocable under Workspace access.

Audit emails contain no workspace navigation link. Without the option selected,
they include only the report and reply instructions. With it selected, they also
include **Accept invitation**. Access starts only after acceptance. A queued
combined email is cancelled if its invitation is accepted, expires or is revoked
before submission. The separate **Invite by email** flow remains available for
invitations restricted to a specific account.
