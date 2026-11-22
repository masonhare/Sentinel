# Changelog

Sentinel app and Windows installer releases share the same version.
Each release is identified by a matching Git tag.

## 0.1.0 - 2026-11-22

The first Sentinel desktop preview.

### Network monitoring

- Monitor traffic visible to your computer, discover devices and explore their recorded activity.
- Learn and review traffic baselines, investigate findings and keep supporting notes together.
- Control active discovery scope and frequency, including one-minute searches for quiet devices.

### Workspaces and accounts

- Use your local network workspace in guest mode, even when the shared server is unavailable.
- Connect your own collector automatically after signing in. Invite IT to investigate shared evidence.
- Change or recover your password, delete your account, and leave workspaces shared with you.
- Export and restore local backups. Restored data opens in guest mode with collection paused.

### UI enhancements

- Added consistent Sentinel branding, compact settings, clearer connection status and smoother panel transitions.
- Kept report confirmation visible with sending, queued and sent states on the report action.
- Separated browser downloads, invitation acceptance and password recovery from the desktop monitoring interface.

### Bug fixes

- Fixed guest startup failures that could leave the app stuck while opening a local workspace.
- Added clear retry feedback when sign-in cannot reach the server, while preserving guest access.
- Kept sign-in transitions in one app window and corrected password-form placement and focus.
- Recovered confirmed stale collector locks without deleting history or terminating unrelated processes.

### Installation and setup

- Added installer checks and guided setup for Wireshark capture tools and Npcap.
- Added a separate server wizard for sender email, AI and trusted HTTPS on a private LAN.
- Simplified installer builds to one command, reused unchanged dependencies and reduced the compressed download size.

This is a Windows preview for private-LAN deployments. The installer is unsigned; public-cloud deployment and automatic updates are not configured.
