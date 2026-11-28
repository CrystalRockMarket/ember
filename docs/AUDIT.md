# Audit record

Ember promises three things about its code:

1. **Open source.** Everything is MIT-licensed and public at `github.com/CrystalRockMarket/ember`.
2. **Inspectable.** Go standard library only, no third-party modules, no generated code, no binary blobs. Release binaries are built with `-trimpath` by `scripts/build-release.sh` from the tagged source, and `SHA256SUMS` is published alongside them.
3. **Audited.** Before each release, the security-relevant code (`internal/policy`, `internal/broker`, `internal/locks`, `internal/audit`, the systemd units and the maintainer scripts) is reviewed by an AI-assisted audit using the strongest model the project can afford, and by a human. Findings and fixes are recorded below.

An audit lowers risk. It doesn't remove it. See [SECURITY.md](../SECURITY.md).

## Status

| Version | Date | Review | Result |
|---|---|---|---|
| 0.1.0-beta.1 | 2026-11-28 | Built with automated tests for the policy classifier, power levels, audit-chain tamper detection, config editing, leak detection and retrieval. **Independent AI-assisted audit: pending.** | Beta. Use on test machines and servers you can rebuild. |

## How to reproduce a build

```sh
git clone https://github.com/CrystalRockMarket/ember && cd ember
git checkout v0.1.0-beta.1
VERSION=0.1.0-beta.1 ./scripts/build-release.sh
sha256sum dist/ember-linux-amd64     # compare with the published SHA256SUMS
```

The Go toolchain version changes the output bytes. Record the one you used (`go version`) with any comparison.

## Audit template (copy for each release)

```
### vX.Y.Z — YYYY-MM-DD
Reviewer(s):      <model + version>, <human>
Scope:            commit <sha>; packages reviewed
Method:           threat model walk-through, denylist bypass attempts, sandbox property review, fuzzing of ClassifyCommand
Findings:         <id> <severity> <summary> → <fix commit>
Residual risks:   …
```
