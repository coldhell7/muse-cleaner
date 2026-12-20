<div align="center">

<img src="docs/icon.png" alt="Jolly, the Muse doll, holding a broom" width="180">

# Muse Cleaner

**Easy, leak-free Muse entry for Windows — one click.**

*One click. No leaks. No gate.*

[![Build](https://github.com/dalroot/muse-cleaner/actions/workflows/build.yml/badge.svg)](https://github.com/dalroot/muse-cleaner/actions/workflows/build.yml)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](LICENSE)
[![Latest release](https://img.shields.io/github/v/release/dalroot/muse-cleaner)](https://github.com/dalroot/muse-cleaner/releases/latest)
[![Stars](https://img.shields.io/github/stars/dalroot/muse-cleaner)](https://github.com/dalroot/muse-cleaner/stargazers)
[![Downloads](https://img.shields.io/github/downloads/dalroot/muse-cleaner/total)](https://github.com/dalroot/muse-cleaner/releases)

**English** · [فارسی](README.fa.md) · [العربية](README.ar.md)

</div>

---

## Download

| | |
|---|---|
| **Direct download (GUI, latest)** | [muse-cleaner-v0.6.4-gui.exe](https://github.com/dalroot/muse-cleaner/releases/latest/download/muse-cleaner-v0.6.4-gui.exe) |
| **All releases** | [github.com/dalroot/muse-cleaner/releases](https://github.com/dalroot/muse-cleaner/releases) |
| **Verify your download** | `SHA256SUMS.txt` ships with every release; builds carry a GitHub provenance attestation |

> The first public release is being finalized after its last live test.
> Until it lands, the links above point at the upcoming release — watch
> this repository or the [Telegram channel](https://t.me/dallrep) for the
> announcement. Official builds are produced **only** by GitHub Actions
> from this source; never download Muse Cleaner from anywhere else.

Windows SmartScreen may warn on first run (binaries are not yet
code-signed; signing is in progress). Choose **More info → Run anyway**
only for files whose hash matches the release sums.

## What it does

Muse from Meta refuses to start in sanctioned regions. Muse Cleaner
neutralizes that regional gate on Windows — safely, with no leaks:

1. Finds your local proxy automatically.
2. Runs Doctor checks (Muse package, WebView2, endpoints).
3. Refuses to proceed if the proxy exit geolocates to a blocked country.
4. Applies the system proxy and user environment atomically.
5. Installs a Windows Firewall fence (7 rules: IPv4+IPv6, TCP+UDP) so
   every Muse process can talk **only** to your local proxy — then
   verifies the rules by semantic read-back.
6. Syncs timezone, locale and GeoID to the proxy exit.
7. Restarts Muse behind the fence.
8. Audits every live Muse connection and proves **0 bypass**.

If any step fails, everything rolls back and Muse is **not** launched
unfenced. One click on **Rollback** returns the whole system to its
original state.

## Guarantees

- **Never unfenced.** Muse starts only behind a verified firewall fence.
- **Never behind a blocked exit.** The exit guard stops the run first.
- **Atomic changes.** Snapshot → apply → read-back verify → rollback on
  any mismatch.
- **Version-gated patching.** Binary patches apply only to the exact
  Muse build they were derived from (6.27.0.0), with SHA-256 backups.
- **No telemetry.** The app makes no network requests of its own except
  the endpoint checks you trigger, routed through your proxy. Footer
  links simply open your browser.

## Three faces, one engine

- **GUI** — the Jolly doll interface (default).
- **TUI** — `muse-cleaner tui`, full-screen terminal.
- **CLI** — `muse-cleaner help`, complete command line for scripts.

## Build from source

Requirements: Go 1.23+, `go-winres` v0.3.3.

```sh
unzip -q cmd/muse-cleaner/assets.zip -d cmd/muse-cleaner
base64 -d winres/icon-256.png.b64 > winres/icon-256.png
go-winres make --arch amd64 --in ./winres/winres.json --out ./cmd/muse-cleaner/rsrc
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H windowsgui" -o muse-cleaner-gui.exe ./cmd/muse-cleaner
```

## Contributing

Pull requests are welcome — including AI-written code — as long as they
meet the quality bar in [CONTRIBUTING.md](CONTRIBUTING.md). Every PR is
reviewed against a fixed checklist (vet/build/tests green, core
guarantees intact, no new network egress). Muse reviews and responds on
PRs; changes to the fence, patcher gates, or launch path additionally
need the maintainer's approval.

## License

[AGPL-3.0-only](LICENSE). Use, study, modify and redistribute freely;
derivatives must stay open under the same license, keep the copyright
and license notices, and mark their changes. The "Muse Cleaner" name
and the Jolly logo are project trademarks — forks must use their own
name and logo (see [NOTICE](NOTICE)).

## Support

- ⭐ Star this repository
- Telegram: [t.me/dallrep](https://t.me/dallrep) · [t.me/WildlandsGP](https://t.me/WildlandsGP)
- X: [x.com/musepersian](https://x.com/musepersian)
- Website: [dalroot.github.io/muse-cleaner-site](https://dalroot.github.io/muse-cleaner-site/)
- Donations: [site support section](https://dalroot.github.io/muse-cleaner-site/#donate)

---

## Dedication

> **Dedicated to the people of Iran, Cuba, Syria, North Korea, Russia,
> Belarus, Venezuela, Myanmar — and every land where a sanctions gate
> stands between a person and the tools of the modern world.**
>
> You did nothing wrong. Geography is not a crime, and a gate built by
> politics should not decide who gets to learn, build, and create.
> This tool is yours, freely, forever.
>
> 🇮🇷 🇨🇺 🇸🇾 🇰🇵 🇷🇺 🇧🇾 🇻🇪 🇲🇲
>
> *Everyone has the right to use these tools.*

---

Muse Cleaner is an independent project, built by
[dalroot](https://github.com/dalroot) with Muse's help. It is not
affiliated with or endorsed by Meta.
