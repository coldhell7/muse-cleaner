# Security Policy

## Supported versions

Only the latest release is supported. Muse Cleaner patches a specific
Muse build (currently 6.27.0.0); patches for other builds ship in new
releases.

## Reporting a vulnerability

Please report security issues privately first:

- Telegram: https://t.me/dallrep (or the support group https://t.me/WildlandsGP)
- GitHub: open a private security advisory on this repository
  (Security → Advisories → Report a vulnerability)

Include: Muse Cleaner version, Muse app version, the failing step, and
the relevant lines from `%LOCALAPPDATA%\MuseCleaner\last-run.log`.
Never include tokens, session files, or proxy credentials.

## Security model (what "secure" means here)

- Muse is never launched unless the firewall fence is installed and
  read-back verified; any failure rolls back atomically.
- The exit guard refuses to run behind a blocked-country exit.
- Patches are version-gated with SHA-256 sidecar backups and one-click
  rollback.
- The app has no telemetry and no network egress of its own beyond the
  user-triggered endpoint checks, which go through the user's proxy.
- Official builds come only from GitHub Actions on this repository and
  ship with `SHA256SUMS.txt` plus a build-provenance attestation.
  Verify hashes before running any download.
