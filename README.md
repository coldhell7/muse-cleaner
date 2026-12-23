<div align="center">

<img src="docs/jolly-v2.webp" alt="Jolly, the Muse Cleaner doll" width="160">

# Muse Cleaner

**100% automatic, leak-free Muse entry for Windows — one click, zero manual setup.**

> **For every land where a sanctions gate stands between people and the tools of the modern world.**<br>
> 🇮🇷 🇨🇺 🇸🇾 🇰🇵 🇷🇺 🇧🇾 🇻🇪 🇲🇲 &nbsp;·&nbsp; *Geography is not a crime. Free, open source, forever.*

<p>
  <a href="https://github.com/dalroot/muse-cleaner/actions/workflows/build.yml"><img src="https://github.com/dalroot/muse-cleaner/actions/workflows/build.yml/badge.svg" alt="Build Status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-AGPL--3.0-blue.svg" alt="License: AGPL-3.0"></a>
  <a href="https://github.com/dalroot/muse-cleaner/releases/latest"><img src="https://img.shields.io/github/v/release/dalroot/muse-cleaner?label=release&color=ff6f61" alt="Latest Release"></a>
  <a href="https://github.com/dalroot/muse-cleaner/stargazers"><img src="https://img.shields.io/github/stars/dalroot/muse-cleaner?style=flat" alt="GitHub Stars"></a>
  <a href="https://github.com/dalroot/muse-cleaner/releases"><img src="https://img.shields.io/github/downloads/dalroot/muse-cleaner/total?color=success" alt="Total Downloads"></a>
</p>

<p>
  <a href="https://github.com/dalroot/muse-cleaner/releases/latest/download/muse-cleaner-v0.7.0-gui.exe"><img src="https://img.shields.io/badge/Download_for_Windows_x64-ff6f61?style=for-the-badge&logo=windows11&logoColor=white" alt="Download for Windows x64"></a>
  <a href="https://github.com/dalroot/muse-cleaner/releases"><img src="https://img.shields.io/badge/All_Releases-24292f?style=for-the-badge&logo=github&logoColor=white" alt="All Releases"></a>
</p>

<p>
  <strong>English</strong> · <a href="README.fa.md">فارسی</a>
  &nbsp;&nbsp;|&nbsp;&nbsp;
  <a href="https://dalroot.github.io/muse-cleaner/">Website</a> ·
  <a href="https://t.me/dallrep">Telegram</a> ·
  <a href="https://x.com/musepersian">X</a> ·
  <a href="https://dalroot.github.io/muse-cleaner/#donate">Donate</a>
</p>

<br>

<img src="docs/screenshot.jpg" alt="Muse Cleaner GUI Screenshot" width="440">

</div>

---

## Download & Verify

| File | Link |
|---|---|
| <img src="https://img.shields.io/badge/-Windows%20x64%20GUI-0078D4?style=flat-square&logo=windows11&logoColor=white" alt="Windows"> | [muse-cleaner-v0.7.0-gui.exe](https://github.com/dalroot/muse-cleaner/releases/latest/download/muse-cleaner-v0.7.0-gui.exe) *(recommended, portable)* |
| 📦 All Releases & Changelogs | [github.com/dalroot/muse-cleaner/releases](https://github.com/dalroot/muse-cleaner/releases) |
| 🔐 Checksums & Provenance | `SHA256SUMS.txt` + GitHub Actions build attestation |

> [!NOTE]
> Official builds are produced **only** by GitHub Actions directly from this source repository. Never download Muse Cleaner from unofficial mirrors or third-party channels.

> [!TIP]
> **Windows SmartScreen:** While builds are not yet Authenticode-signed, Windows may show *"Windows protected your PC"* on first run. Only click **More info → Run anyway** after matching the file's SHA-256 hash against `SHA256SUMS.txt`.


### 🧪 Beta: v0.8.0-beta.6 (internal proxy)

A separate **prerelease beta** is available for testing: [Muse Cleaner v0.8.0-beta.6](https://github.com/dalroot/muse-cleaner/releases/tag/v0.8.0-beta.6) — [download the GUI](https://github.com/dalroot/muse-cleaner/releases/download/v0.8.0-beta.6/muse-cleaner-v0.8.0-beta.6-gui.exe).

> [!WARNING]
> This is an experimental prerelease, separate from the stable v0.7.0 above, which remains the recommended download. The beta adds a built-in **internal proxy**, so Muse needs no separate VPN: turn on **Muse internal proxy** in the app, then click **AutoFix + Launch Muse**.

---

## 🚀 Quick Start (Everything Is Automatic)

You do **not** need to configure proxies, edit Windows Firewall rules, or change your timezone manually. **One click does everything automatically:**

1. **Keep your local proxy running** (v2rayN / Xray / Clash / Happ / Sing-box) on a **non-sanctioned exit country**.
2. **Open `muse-cleaner-gui.exe`** — single portable file, no installer, zero external runtime dependencies.
3. **Click `AutoFix + Launch Muse`** and approve UAC when asked.

Muse Cleaner automatically detects your proxy, checks your exit IP, applies proxy settings, installs & verifies the 7 firewall rules, syncs timezone/locale, launches Muse, and audits live connections for **0 bypass**. If anything fails, it rolls everything back automatically.

> **Need to undo everything?** Click **`Rollback`** at any time — one click restores your original proxy, firewall rules, and region settings.

---

## 🍎 macOS Version

A native build for Mac (Intel and Apple silicon, macOS 13+) with the same AutoFix flow. Its interface opens in your browser but is served only from your own Mac (`127.0.0.1`). It is in Persian, with an English button.

1. Install Meta's Muse in `/Applications` and start your VPN or proxy client.
2. Unzip `muse-cleaner-v<version>-mac.zip`. The app is not notarized, so allow it once: `xattr -dr com.apple.quarantine "Muse Cleaner.app"`
3. Open **Muse Cleaner** and click **AutoFix + Launch Muse**.

| | Windows | macOS |
|---|---|---|
| Fence | 7 firewall rules (admin), stay until Rollback | Kernel sandbox around Muse and its child processes; no admin; ends with Muse |
| DNS | via proxy | via proxy; the local resolver is closed to Muse |
| Time zone / region | changed system-wide | set for Muse only |
| Live guard | – | closes Muse on the first direct connection while Muse Cleaner is open |
| Binary patches (and the re-patch `watch`) | yes | not included |
| Support report, desktop shortcut | yes | yes |

**Limits:** always start Muse from Muse Cleaner; opened from the Dock it is **not** fenced. Embedded web views run in Apple's own network process, outside the fence: they follow the system proxy and are covered by the audit and guard instead. In TUN mode there is no fence. Clean leaves the keychain and `Application Support` untouched.

Build it on any OS with `go run ./scripts/package-mac` (output in `dist/`). Commands: `"Muse Cleaner.app/Contents/MacOS/muse-cleaner" help`.

---

## ✨ What It Does

1. **Detect local proxy** — Finds your active local SOCKS5/HTTP proxy automatically.
2. **Doctor check** — Inspects the Muse package, WebView2 runtimes, and required endpoints.
3. **Exit guard (not Iran)** — Refuses to continue if your proxy exit geolocates to a blocked country.
4. **Apply proxy settings (atomic)** — Updates system proxy and user environment variables safely.
5. **Firewall fence (atomic)** — Installs 7 Windows Firewall outbound block rules (`IPv4 + IPv6`, `TCP + UDP`) so every Muse process can talk **only** to your local proxy — then verifies coverage by semantic read-back.
6. **Sync timezone & locale** — Matches Windows TimeZone, Culture, and GeoID to your proxy exit region.
7. **Restart Muse** — Relaunches Muse strictly behind the verified fence.
8. **Audit & verify** — Inspects live Muse connections and confirms **0 bypass**.

If any step fails, **everything rolls back automatically** and Muse is **never** launched unfenced.

---

## 🛡️ Privacy & Security

- **No telemetry, no analytics, no tracking.** Zero data is collected or sent to any developer server.
- **No external runtime dependencies.** Built in pure Go using Windows system APIs only.
- **Local-first / offline core.** Config inspection, firewall management, cache cleanup, timezone sync, and verification run 100% locally. The **only** outbound network checks happen when you trigger them (exit IP/country & endpoint checks), routed through **your local proxy**.
- **Browser-only links.** Clicking footer links simply opens your default browser; the app never phones home for them.
- **Never unfenced.** Muse launches only after all 7 firewall rules are installed and read-back verified.
- **Atomic & reversible.** Snapshot → apply → read-back verify → automatic rollback on any mismatch.
- **Version-gated patching.** Binary patches apply **only** to exact supported Muse builds (`6.27.0.0` and `6.36.100.0`; v0.7.0 patches 63 methods), with SHA-256 `.musebak` sidecar backups kept locally.
- **Transparent CI builds.** Official binaries are compiled in the open via [GitHub Actions](.github/workflows/build.yml) with `SHA256SUMS.txt` and build provenance attestations.

---

## 🖥️ Three Faces, One Engine

| Mode | Command / Usage | Best for |
|---|---|---|
| **GUI** | Double-click `muse-cleaner-gui.exe` *(or `muse-cleaner gui`)* | Everyday one-click use with Jolly |
| **TUI** | `muse-cleaner` *(in terminal)* | Full-screen keyboard terminal UI |
| **CLI** | `muse-cleaner help` | Scripting, automation, diagnostics |

```powershell
muse-cleaner autofix          # One-click atomic repair + launch + verify
muse-cleaner doctor           # Inspect Muse package, proxy, and endpoints
muse-cleaner proxy force on   # Install & verify firewall fence (elevated)
muse-cleaner proxy verify     # Audit live Muse connections (confirm 0 bypass)
muse-cleaner patch --dry-run  # Check patch status without modifying files
muse-cleaner rollback         # Restore proxy, fence, environment & patches
muse-cleaner help             # Full command list
```

---

## ❓ FAQ

<details>
<summary><b>Does Muse Cleaner send any of my data to your servers?</b></summary>

No. We do not operate any backend or telemetry server. Logs stay locally at `%LOCALAPPDATA%\MuseCleaner\last-run.log`.
</details>

<details>
<summary><b>Why does Windows Defender or SmartScreen warn me?</b></summary>

Because binaries are currently **unsigned** (no commercial EV/OV certificate yet) and manage Windows Firewall rules, SmartScreen or heuristics may warn on first run. Audit the source, check the Actions build log, and verify `SHA256SUMS.txt` before running.
</details>

<details>
<summary><b>Does the firewall fence affect my other apps or browser?</b></summary>

No. The 7 outbound block rules apply **only** to Muse executables and its WebView2 runtime processes.
</details>

<details>
<summary><b>Which proxy apps are supported?</b></summary>

Any local proxy exposing **SOCKS5** or **HTTP** on `127.0.0.1` (v2rayN, Xray, Sing-box, Clash, Happ, Nekoray, etc.).
</details>

<details>
<summary><b>Does it require Administrator rights every time I open it?</b></summary>

No. It runs as `asInvoker` by default. Read-only actions need no elevation; UAC is requested **only** when installing firewall rules or changing the system timezone.
</details>

<details>
<summary><b>How do I completely revert all changes?</b></summary>

Click **`Rollback`** in the GUI to remove Muse Cleaner firewall rules and restore your saved settings.
</details>

<details>
<summary><b>Can I fork, modify, or redistribute Muse Cleaner?</b></summary>

Yes! It is open source under **AGPL-3.0**. Distributed derivatives must stay open under the same license, credit the original project, and use their own name and logo (see [NOTICE](NOTICE)).
</details>

---

## 🛠️ Build from Source

**Requirements:** Go 1.23+, [`go-winres`](https://github.com/tc-hib/go-winres) v0.3.3.

```sh
unzip -q cmd/muse-cleaner/assets.zip -d cmd/muse-cleaner
base64 -d winres/icon-256.png.b64 > winres/icon-256.png
go-winres make --arch amd64 --in ./winres/winres.json --out ./cmd/muse-cleaner/rsrc
GOOS=windows GOARCH=amd64 go vet ./...
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H windowsgui" -o muse-cleaner-gui.exe ./cmd/muse-cleaner
```

> Do not pack binaries with UPX or strip Go build info — keeping standard Go metadata avoids unnecessary antivirus false positives.

---

## 🤝 Contributing

Pull requests are welcome — including AI-assisted code — as long as they pass the checklist in [CONTRIBUTING.md](CONTRIBUTING.md):

- `go vet ./...`, builds, and tests are green.
- Core safety guarantees remain intact (never launch unfenced, never weaken exit guard).
- No new undocumented network egress or telemetry.

Changes to the firewall fence, patcher version gates, or launch path additionally require maintainer approval.

---

## 📜 License & Trademarks

- **Code:** [AGPL-3.0-only](LICENSE). Use, study, modify, and redistribute freely; derivatives must stay open under `AGPL-3.0`, keep copyright/license notices, and mark changes.
- **Name & Logo:** The **"Muse Cleaner"** name and **Jolly** doll logo are project trademarks — forks must use their own name and logo (see [NOTICE](NOTICE)).

---

## 🌐 Community & Support

- ⭐ **Star this repository** to support the project
- 🌍 **Website:** [dalroot.github.io/muse-cleaner](https://dalroot.github.io/muse-cleaner/)
- 📢 **Telegram:** [t.me/dallrep](https://t.me/dallrep) · [t.me/WildlandsGP](https://t.me/WildlandsGP)
- 𝕏 **X (Twitter):** [x.com/musepersian](https://x.com/musepersian)
- 🐛 **Issues & ideas:** [GitHub Issues](https://github.com/dalroot/muse-cleaner/issues)
- ❤️ **Donations:** [dalroot.github.io/muse-cleaner/#donate](https://dalroot.github.io/muse-cleaner/#donate)

---

<div align="center">

<sub>Dedicated to the people of Iran, Cuba, Syria, North Korea, Russia, Belarus, Venezuela, and Myanmar.<br>You did nothing wrong. Everyone has the right to learn, build, and create.<br><br>Muse Cleaner is an independent open-source project built by <a href="https://github.com/dalroot">dalroot</a> with Muse's help. Not affiliated with or endorsed by Meta.</sub>

</div>
