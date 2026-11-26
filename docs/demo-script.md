# Clinic demo: manager and contracted IT

## Launch and sign in

Start `.\start-server.cmd --demo-seed` from the repository root. Build the normal installer with `.\build-desktop.cmd`. Close Sentinel, then explicitly launch the demo with `.\desktop\dist\win-unpacked\Sentinel.exe --demo`. The same executable can be launched normally for real capture; the installer and its finish button always launch normal mode. A demo server does not switch a normal app into simulation. Stop the previous server before switching modes because both modes use the same ports. Use separate Windows computers/profiles for the manager and technician when demonstrating simultaneous desktop sessions. Browser links handle invitations and password resets; network dashboards run in the desktop app.

The demo has separate accounts and databases under `.sentinel/demo/`. Generated demo passwords are in `.sentinel/demo/portal/demo-accounts.json`.

| Character | Account | Initial access |
| --- | --- | --- |
| John Manager | john@clinic.com | Clinic owner; the desktop connects its synthetic collector automatically |
| Bob IT | tech@clinic.test | Own workspace; no clinic access before invitation |

### Demo emails stay local

Demo mode never sends SMTP messages, regardless of recipient or saved real sender credentials. It uses a fictional sender and does not load the real sender password. No real inbox is needed.

Configure the manager recipient as `john@clinic.com` and the IT recipient as `tech@clinic.test`. In **Settings > Email activity > Demo outbox**, completed messages show **Simulated - not sent**. Select **View preview** to inspect their text. Full `.eml` files, including report attachments and reset links, are saved under `.sentinel/demo/portal/demo-mail/` on the server computer. Open them with a mail reader; password-reset previews are available only from these local files, not a public inbox endpoint.

For password recovery, request a reset for a demo account, open the newest local message, and follow its link. The link expires after 30 minutes and works once. An unknown account still receives the same generic response without generating a message. A restart using the updated server also prevents previously queued demo messages from reaching SMTP. Messages already accepted by Gmail before this change can still generate Gmail retry notices.

## Progressive clinic traffic

No accounts contain prepared profiles, findings, review outcomes, investigation notes or sent-email statuses on first launch. Device identities come from synthetic network responses processed by the production discovery/classification pipeline.

Nine fixed clinic devices become available after approximately 2, 4, 10, 20, 34, 52, 74, 100 and 130 seconds. Intervals get longer; there are no numbered extra devices or later arrival bursts. The inventory is ExamRoom1-PC, Reception-IPP-Printer, VitalSigns-Monitor-01, Triage-Nurse-Laptop, Staff-Tablet, Clinic-Gateway-Router, WaitingRoom-SmartTV, EHR-Records-NAS and Unregistered-Guest-Device. Identification and five-second observation flushes add visible delay. The guest can answer discovery at 130 seconds and begins traffic at 160 seconds; a discovery-only view requires a search during that gap. Traffic from the fixed inventory continues afterward.

## Record the user story

1. **Manager: establish normal behavior.** View the discovered clinic devices. On Dashboard, select the provisional 10-second learning window and start baseline learning. Allow approximately 90 seconds of usable evidence; review candidates and explicitly approve eligible profiles, especially Triage-Nurse-Laptop. Late arrivals need sufficient evidence before they can be approved. Nothing approves itself.
2. **Manager: configure email previews.** In Settings, use the demo manager and IT addresses above. Enable immediate finding notifications and audit reports, then save. Create a test preview and inspect it in Demo outbox. Older findings are not sent as fresh alerts.
3. **Manager: investigate.** About 20 seconds after its approved baseline is built, the nurse laptop sends a ten-second backup upload to `backup-vault.healthbackup.test`. It repeats every two minutes while not learning. The normal detector determines finding type, grouping, risk and rationale from this evidence. Other rotating destination/volume deviations also use the same detector. Inspect the simulated notification in Demo outbox, then open the qualifying alert in Sentinel, inspect the baseline comparison and request an explanation. A configured AI provider generates an AI explanation; otherwise show the labeled local template honestly. Novelty alone does not establish an attack, and short learning does not establish a mature off-hours schedule.
4. **Manager: request support.** Review and confirm an IT report. Its button changes to **Report preview ready**. Inspect the local preview and full report attachment. In **Workspace access > Share a link**, create a private invitation and give it to Bob. An invitation included in a report remains a real, single-use demo access link and must be accepted.
5. **Technician: accept and review.** Open the invitation link, sign in as Bob, and accept. Open Sentinel and select **Clinic — Investigator**. Add an attributed investigation comment and explicitly record the outcome. Compare both desktop views of the same evidence.
6. **Manager: see the conclusion.** Show Bob's saved comment and outcome appearing in John's view of the same finding.
7. **Technician: explain the result.** Show the saved investigation outcome. Email replies are outside Sentinel and are not simulated as actual inbox delivery.

Network evidence and email delivery are simulated. Authentication, invitation acceptance, baseline review, investigation comments, and outcomes execute through the actual application flow. AI still requires a configured server provider.

## Reset and restart

- **Keep the scenario:** stop and rerun `.\start-server.cmd --demo-seed`. Its own accounts, invitations, email settings and evidence persist.
- **Clear traffic only:** owner Settings → Reset network data. Confirm `RESET NETWORK`. This restarts the arrival timeline and clears network evidence/baselines/reviews, preserving accounts, invitations and email settings.
- **Clear email fields only:** owner Settings → Reset email settings → confirm. This clears this workspace's recipients and preferences; the operator-managed sender stays connected. It disables automatic channels, and cancels pending messages. It preserves network evidence, accounts and past delivery history. Already submitted mail cannot be recalled.
To **restart the whole demo**, close both desktop apps and press Ctrl+C in the server terminal first, then run:

```powershell
.\start-server.cmd --demo-seed --reset-demo
```

The previous `.sentinel/demo` directory is archived under `.sentinel/shared/archive/demo-reset-*`. The new demo has fresh account passwords, empty email fields, no invitations, and no learned or reviewed network state. Running/locked demos are refused. Real capture stays unchanged. Archives remain on disk and are not secure deletion.

Keep the server terminal open. Ctrl+C stops the shared server; closing Sentinel stops its local collector. Synchronized history remains saved.
