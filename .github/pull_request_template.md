## What this changes

<!-- One concern per PR. What and why. -->

## Checklist

- [ ] `go vet` clean, both binaries build, tests compile (CI will verify)
- [ ] Core guarantees intact (never launch unfenced / Iran exit; atomic
      apply + read-back verify + rollback; patcher version-gated with
      SHA-256 backups)
- [ ] No new network egress, telemetry, or phone-home
- [ ] Tests added/updated for fence, range, or patcher logic changes
- [ ] GUI changes: exercised and described (screenshots if visual)
- [ ] Commits signed off (`git commit -s`)

## Notes for the reviewer

<!-- Anything non-obvious: mechanism, trade-offs, AI assistance used. -->
