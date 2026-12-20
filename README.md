# Muse Cleaner

**Easy, leak-free Muse entry for Windows — one click.**

Muse Cleaner gets Muse from Meta running on Windows in regions where the
app refuses to start, without leaking your real network identity. It forces
every Muse process to talk only to your local VPN proxy, syncs the system
timezone/locale to the proxy exit, applies the small in-place patches Muse
needs to start, and then *proves* with a live connection audit that no
traffic bypasses the proxy.

People in sanctioned countries did nothing wrong. This tool exists so they
can use the same software as everyone else — safely, with no leaks.

![Muse Cleaner](https://dalroot.github.io/muse-cleaner-site/)

## Guarantees (the core of this project)

- **Never unfenced.** Muse is never launched unless the firewall fence is
  installed and read-back verified. If any step fails, everything rolls
  back and Muse is not started.
- **Never behind an Iran exit.** AutoFix refuses to proceed when the
  proxied exit geolocates to Iran.
- **Atomic changes.** Proxy settings, firewall rules, and timezone/locale
  sync are applied as transactions with snapshot, read-back verification,
  and automatic rollback on any mismatch.
- **Version-gated patching.** Binary patches apply only to the exact Muse
  build they were derived from (6.27.0.0), with SHA-256 sidecar backups and
  one-click rollback.
- **No telemetry, no phone-home.** The app makes no network requests of its
  own except the endpoint checks you trigger (Doctor), routed through your
  proxy. Footer links simply open your browser.

## Download

Official builds are produced by GitHub Actions from this source — see
[Releases](../../releases). Every release ships `SHA256SUMS.txt` and a
build-provenance attestation: verify your download before running it.

Windows SmartScreen may warn on first run (the binaries are not yet
code-signed; signing is in progress). Choose **More info → Run anyway** only
for files whose hash matches the release sums.

## How it works

AutoFix runs eight steps: detect local proxy → Doctor (package + endpoints)
→ exit guard → apply system proxy + user environment → firewall fence
(7 rules, IPv4+IPv6, TCP+UDP, semantic read-back verification) → sync
timezone/locale/GeoID to the exit → restart Muse → verify (live audit of
every Muse connection; bypass must be 0).

Three faces in one binary: the Jolly GUI (default), a terminal UI
(`muse-cleaner tui`), and a full CLI (`muse-cleaner help`).

## Build from source

Requirements: Go 1.23+, `go-winres` v0.3.3.

```sh
cat cmd/muse-cleaner/assets.b64.* | base64 -d > /tmp/assets.zip
unzip -q /tmp/assets.zip -d cmd/muse-cleaner
base64 -d winres/icon-256.png.b64 > winres/icon-256.png
go-winres make --arch amd64 --in ./winres/winres.json --out ./cmd/muse-cleaner/rsrc
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H windowsgui" -o muse-cleaner-gui.exe ./cmd/muse-cleaner
```

(The doll animation frames and the icon PNG are stored base64-encoded so
the repository can be managed with text tooling; CI decodes them the same
way.)

## Contributing

Pull requests are welcome — including AI-written code — as long as they
meet the quality bar in [CONTRIBUTING.md](CONTRIBUTING.md). Every PR is
reviewed against a fixed checklist (vet/build/tests green, core guarantees
intact, no new network egress). Muse reviews and responds on PRs;
changes to the fence, patcher gates, or launch path additionally need the
maintainer's approval.

## License

[AGPL-3.0-only](LICENSE). You may use, study, modify, and redistribute
Muse Cleaner freely; derivatives must stay open under the same license,
keep the copyright and license notices, and mark their changes. The
"Muse Cleaner" name and the Jolly logo are trademarks of the project —
forks must use their own name and logo (see [NOTICE](NOTICE)).

## Support the project

- ⭐ Star this repository
- Telegram: https://t.me/dallrep
- X: https://x.com/musepersian
- Website: https://dalroot.github.io/muse-cleaner-site/

---

## فارسی

Muse Cleaner ورود آسان و بدون نشت به Muse را در ویندوز ممکن می‌کند؛
به‌ویژه برای کاربرانی که به‌خاطر تحریم جغرافیایی از اجرای برنامه محروم‌اند.
برنامه همهٔ ترافیک Muse را فقط از پروکسی محلی عبور می‌دهد، تایم‌زون و
لوکیل سیستم را با خروجی پروکسی همگام می‌کند، پچ‌های لازم را اعمال می‌کند
و در پایان با ممیزی زنده ثابت می‌کند که هیچ اتصالی از پروکسی دور نمی‌زند.
اگر هر مرحله خطا بدهد، همه‌چیز برمی‌گردد و Muse اجرا نمی‌شود.

بیلدهای رسمی فقط از GitHub Actions همین ریپو ساخته می‌شوند و با هش
SHA-256 قابل راستی‌آزمایی‌اند. مشارکت و PR — حتی با کد نوشتهٔ هوش
مصنوعی — با رعایت معیارهای کیفی پروژه پذیرفته می‌شود.
