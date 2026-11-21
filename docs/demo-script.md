# Clinic demo: manager and contracted IT

## Launch and sign in

Run `.\start.cmd --demo-seed` (Linux: `sh ./start.sh --demo-seed`). The same command starts the website, portal and synthetic collector. Use the URL printed by the launcher: the registered HTTPS hostname when browser-trusted HTTPS is configured, otherwise the detected LAN HTTPS address (or localhost for explicitly local-only/offline operation). The hostname setup and certificate are shared host infrastructure, not a shared network/account database. Stop the previous launcher before switching modes because both modes use the same port.

The demo has its own accounts, collector key, email settings and databases under `.sentinel/demo/`. Real-mode account/capture paths are not read or copied. LAN address and TLS files can be shared. The separate legacy `--clinic` demo is unchanged.

The launcher creates these accounts automatically, with generated demo-only passwords saved in `.sentinel/demo/portal/demo-accounts.json`:

| Character | Account | Initial access |
| --- | --- | --- |
| John Manager | john@clinic.com | Clinic owner; synthetic collector already paired |
| Bob IT | tech@clinic.test | Own empty network; no clinic access before invitation |

Open Chrome and Edge side by side on one computer, both using the same portal URL. Sign into Chrome as John and Edge as Bob. These are independent sign-ins to the same running demo portal. Signing out or switching workspaces does not stop or redirect collection. Bob's empty own workspace does not collect browser/phone traffic; he can investigate the invited clinic without a collector of his own.

## Progressive clinic traffic

No accounts contain prepared profiles, findings, review outcomes, investigation notes or sent-email statuses on first launch. Device identities come from synthetic network responses processed by the production discovery/classification pipeline.

Nine fixed clinic devices become available after approximately 2, 4, 10, 20, 34, 52, 74, 100 and 130 seconds. Intervals get longer; there are no numbered extra devices or later arrival bursts. The inventory is ExamRoom1-PC, Reception-IPP-Printer, VitalSigns-Monitor-01, Triage-Nurse-Laptop, Staff-Tablet, Clinic-Gateway-Router, WaitingRoom-SmartTV, EHR-Records-NAS and Unregistered-Guest-Device. Identification and five-second observation flushes add visible delay. The guest can answer discovery at 130 seconds and begins traffic at 160 seconds; a discovery-only view requires a search during that gap. Traffic from the fixed inventory continues afterward.

## Record the user story

1. **Manager: establish normal behavior.** View the discovered clinic devices. On Dashboard, select the provisional 10-second learning window and start baseline learning. Allow approximately 90 seconds of usable evidence; review candidates and explicitly approve eligible profiles, especially Triage-Nurse-Laptop. Late arrivals need sufficient evidence before they can be approved. Nothing approves itself.
2. **Manager: enable real email delivery.** In Settings, enter the real manager-role work inbox and real IT-role support inbox. Sentinel uses its operator-managed sentinelnet.noreply@gmail.com sender; managers do not enter SMTP credentials. Enable immediate finding emails and audit delivery, then save. Demo account addresses do not supply email inboxes. Enable alerts before waiting for the new deviation: older findings are not sent as fresh immediate alerts. Send a test email if needed.
3. **Manager: investigate.** About 20 seconds after its approved baseline is built, the nurse laptop sends a ten-second backup upload to `backup-vault.healthbackup.test`. It repeats every two minutes while not learning. The normal detector determines finding type, grouping, risk and rationale from this evidence. Other rotating destination/volume deviations also use the same detector. Open a new qualifying alert from the manager inbox, inspect the baseline comparison and request an explanation. A configured AI provider generates an AI explanation; otherwise show the labeled local template honestly. Novelty alone does not establish an attack, and short learning does not establish a mature off-hours schedule.
4. **Manager: request support.** Enter a question and send an audit to the IT test inbox through Sentinel's review/confirm flow. Download the HTML attachment and open it in a browser; Gmail's attachment preview may display its source text. In **Workspace access > Share a link**, create a private invitation without entering an email, and copy it to the technician browser. Bob accepts while signed in as `tech@clinic.test`. Alternatively, enable **Include a workspace invitation** in the report form; Sentinel creates and includes the invitation automatically when the report is sent. The technician still has to accept it to gain access. The fictional `.test` account uses the private link; the report can still arrive at the real IT test inbox.
5. **Technician: accept and review.** Read the actual audit email in the IT-role Gmail inbox. In Edge, signed in as Bob, accept the private invitation and select **Clinic — Investigator**. Show Chrome and Edge side by side displaying the same clinic evidence and ongoing updates. Add an attributed investigation comment and explicitly record the review outcome. State what was checked and what remains uncertain; do not claim a backup is approved without investigating the scenario.
6. **Manager: see the conclusion.** Show Bob's saved comment and outcome appearing in John's view of the same finding.
7. **Technician: reply by email.** In the IT Gmail inbox, click Reply on the audit email, verify the recipient is the manager's configured Reply-To address, and send a manual response. Show its arrival in the manager inbox. This reply is outside Sentinel and is not imported into investigation comments.

All application actions, comments, email submissions and manual replies actually execute over visibly simulated traffic. Cut waiting and long setup from the recording; do not replace these actions with preloaded resolutions. Mail-server acceptance is distinct from mailbox arrival/read confirmation.

## Reset and restart

- **Keep the scenario:** stop and rerun `.\start.cmd --demo-seed`. Its own accounts, invitations, email settings and evidence persist.
- **Clear traffic only:** owner Settings → Reset network data. Confirm `RESET NETWORK`. This restarts the arrival timeline and clears network evidence/baselines/reviews, preserving accounts, invitations and email settings.
- **Clear email fields only:** owner Settings → Reset email settings → confirm. This clears this workspace's recipients and preferences; the operator-managed sender stays connected. It disables automatic channels, and cancels pending messages. It preserves network evidence, accounts and past delivery history. Already submitted mail cannot be recalled.
To **restart the whole demo**, press Ctrl+C in the launch terminal first, then run:

```powershell
.\start.cmd --demo-seed --reset-demo
```

The previous `.sentinel/demo` directory is archived under `.sentinel/shared/archive/demo-reset-*`. The new demo has fresh account passwords, empty email fields, no invitations, and no learned or reviewed network state. Running/locked demos are refused. Real capture stays unchanged. Archives remain on disk and are not secure deletion.

Keep the launch terminal open throughout both characters' scenes. Ctrl+C stops its portal and collector. An interrupted collector stops live updates; a running portal can still show synchronized history. Stopping the portal makes its website unavailable.
