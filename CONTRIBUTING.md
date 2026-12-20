# Contributing to Muse Cleaner

Pull requests are welcome — from humans and from AI coding agents alike.
What matters is the quality bar below, not who (or what) typed the code.

## The bar (every PR is reviewed against this checklist)

1. **Builds clean.** `GOOS=windows GOARCH=amd64 go vet ./...` passes, both
   binaries build, and the test packages compile. CI enforces this.
2. **Core guarantees intact.** A PR must never weaken these:
   - Muse is never launched unfenced or behind an Iran exit.
   - Every system change is atomic: snapshot → apply → read-back verify →
     rollback on any mismatch.
   - Patcher stays gated on the exact Muse build with SHA-256 backups.
   - No new network egress, no telemetry, no phone-home. Footer links may
     only open the user's browser.
3. **Scoped and readable.** One concern per PR, a diff a reviewer can
   follow, comments that explain *why* where the mechanism is non-obvious.
4. **Tested.** Fence/range/patcher logic changes come with unit tests.
   GUI changes describe how they were exercised (screenshots welcome).

Changes touching the firewall fence, the patcher gates, or the launch path
additionally need the maintainer's explicit approval before merge.

## Process

- Fork, branch, open a PR against `main`. Fill in the PR template.
- Muse reviews every PR, responds on the thread, and merges PRs that meet
  the bar. Each merge is reported to the maintainer with its link.
- Sign off your commits (`git commit -s`) — the DCO line certifies you may
  contribute the code under AGPL-3.0-only. Contributions are licensed
  under the project license (inbound = outbound).

## Style

- Go: `gofmt`, stdlib-first, no new dependencies without discussion.
- Windows API access goes through `pkg/win32`; keep COM handling in
  `pkg/win32/com.go` patterns (explicit HRESULT checks, no silent drops).
- User-facing strings stay in English in the app; docs may add Persian.

## Reporting bugs

Open an issue with: Muse Cleaner version, Muse app version, the failing
AutoFix step, and the matching lines from
`%LOCALAPPDATA%\MuseCleaner\last-run.log`. Never paste tokens, session
files, or your proxy credentials.

## PR transparency standard

Every pull request in this repository is complete and transparent. The
PR body always states:

- **What and why** — the change and its mechanism, file by file.
- **Exact authorship** — the precise model (or person) that wrote the
  code, e.g. "Muse Spark 1.3 (Muse by Meta), acting as JollyMuse".
- **Date and time** — Asia/Tehran and UTC.
- **Verification** — exact commands run, their results, and what was
  not verified.
- **Risks** — trade-offs, failure modes, and the rollback path.
- **Handoff** — what the Antigravity agent live-tests on the Windows
  PC, and dalroot's final review.

A PR that hides any of this is not ready to merge.

## Maintainer bot

Pull requests, reviews, and merges on this repository are handled by
**JollyMuse** (jollymuse[bot]), Muse's GitHub App identity. If a
change looks wrong, say so on the PR — a human (dalroot) owns the final
call on the fence, patcher gates, and launch path.
