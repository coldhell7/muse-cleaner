# Muse Cleaner — Windows signing standard (2026)

Goal: run smoothly on Windows with no SmartScreen scare and minimal
antivirus friction, as a clean open-source app. Verified facts (Microsoft
Learn, checked 2026-12-21):

- No non-Store signature gives day-one zero warnings in 2026. EV's instant
  SmartScreen bypass was removed in 2024; OV, EV and Azure all build
  reputation from publisher identity + file hash over time. Signing every
  release with the same identity (RFC3161-timestamped) is what makes later
  releases inherit trust.
- Azure Artifact Signing ($9.99/mo) is limited to organizations in
  US/CA/EU/UK+ and individuals in US/Canada only. Not available to an
  individual in Iran.
- US CAs (Sectigo, DigiCert, SSL.com) bar issuance to Iran under OFAC.
  Certum (Poland/EU) does not list Iran as banned; its Open Source
  code-signing certificate (cloud, SimplySign) starts at EUR 49/year and
  is the cheapest legitimate own-name route. Confirm in writing with
  Certum that an Iran-resident individual can pass identity validation,
  and arrange an internationally usable payment method, before paying.
- Microsoft Store MSIX is re-signed by Microsoft (zero SmartScreen), and
  individual registration is now free, but Iran account eligibility is
  unconfirmed by Microsoft and Store policy 10.2 certification risk is
  high for an app that patches another app's DLLs and changes firewall /
  timezone settings. Not the primary path for Muse Cleaner as-is.
- SignPath Foundation signs qualifying OSS for free, but excludes tools
  that circumvent security measures; Muse Cleaner's DLL patching likely
  falls under that exclusion. Publisher shown would be the Foundation.
- Self-signed certificates give no public trust. Do not use for releases.

## Release hygiene (do for every release, signed or not)
1. Build with embedded version info + manifest (already in v0.6.2).
2. Sign inner .exe files first, then the installer/zip payload exes, with
   sign.ps1 (SHA256 + RFC3161 timestamp). Verify with signtool verify /pa.
3. Publish SHA-256 of every file next to the download; one consistent
   download location (GitHub Releases).
4. Upload the exact release files to VirusTotal; dispute each vendor flag
   with that vendor directly (VirusTotal itself cannot whitelist).
5. Submit the exact release file to Microsoft Defender as a developer:
   https://www.microsoft.com/en-us/wdsi/filesubmission — "Software
   developer", "incorrectly detected as malware", include the detection
   name, SHA-256, and a plain-English description of what the app does
   (firewall rules via INetFwPolicy2, proxy settings, timezone sync,
   Muse DLL gate patches with backup/rollback). Determinations are
   per-file; a consistent signer identity speeds repeat handling.
6. Never pack/obfuscate the binary (no UPX); keep Go build info intact.

## One-time setup (Certum Open Source route)
1. Email Certum support: confirm code-signing validation for an individual
   residing in Iran with Iranian ID, Open Source cloud certificate.
2. Order "Open Source Code Signing" (cloud / SimplySign), complete
   identity validation, install SimplySign Desktop, log in.
3. Run sign.ps1 on the release exes; it finds the certificate in the
   Windows store by subject and signs + timestamps + verifies.
4. From then on, every release is signed with the same identity so
   SmartScreen/Defender reputation accumulates.
