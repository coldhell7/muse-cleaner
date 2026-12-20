## Summary

<!-- What this PR does and why, in plain words. One concern per PR. -->

## Changes

<!-- File by file: what changed and the mechanism behind it. -->

## Authorship & transparency

- **Written by:** <!-- exact model or person, e.g. Muse Spark 1.3 (Muse by Meta), acting as JollyMuse -->
- **Date/time:** <!-- YYYY-MM-DD HH:MM Asia/Tehran (HH:MM UTC) -->
- **Directed by:** dalroot
- **Reviewed by:** <!-- Muse review + dalroot final review -->

## Verification

<!-- Exact commands run and their results. State what was NOT verified. -->

- [ ] `go vet` clean, both binaries build, tests compile (CI verifies)
- [ ] Live test performed or explicitly pending (say which, and where)

## Guarantees checklist

- [ ] Core guarantees intact (never launch unfenced / blocked exit;
      atomic apply + read-back verify + rollback; patcher version-gated
      with SHA-256 backups)
- [ ] No new network egress, telemetry, or phone-home
- [ ] Tests added/updated for fence, range, or patcher logic changes
- [ ] GUI changes: exercised and described (screenshots if visual)
- [ ] Commits signed off (`git commit -s`)

## Risks & notes

<!-- Trade-offs, failure modes, rollback path, anything non-obvious. -->

## Handoff

- **Live test:** Antigravity agent (Windows PC) — <!-- what to run, expected result -->
- **Final review:** dalroot
