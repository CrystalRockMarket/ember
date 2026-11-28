# Audit record

Ember promises three things about its code:

1. **Open source.** Everything is MIT-licensed and public at `github.com/CrystalRockMarket/ember`.
2. **Inspectable.** Go standard library only, no third-party modules, no generated code, no binary blobs. Release binaries are built with `-trimpath` by `scripts/build-release.sh` from the tagged source, and `SHA256SUMS` is published alongside them.
3. **Audited.** Before each release, the security-relevant code (`internal/policy`, `internal/broker`, `internal/locks`, `internal/audit`, the systemd units and the maintainer scripts) is reviewed by an AI-assisted audit using the strongest model the project can afford, and by a human. Findings and fixes are recorded below.

An audit lowers risk. It doesn't remove it. See [SECURITY.md](../SECURITY.md).

## Status

| Version | Date | Review | Result |
|---|---|---|---|
| 0.1.0-beta.2 | 2026-11-28 | Security release for S1/S2 below. Automated tests cover every reported bypass string, legitimate read commands, read-profile sandbox properties, hidden credential paths, audit-log locking, duplicate-prev detection and the existing suite. **Independent AI-assisted audit: pending.** | Beta. Use on test machines and servers you can rebuild; beta.2 is the only release that fixes S1/S2. |
| 0.1.0-beta.1 | 2026-11-28 | Built with automated tests for the policy classifier, power levels, audit-chain tamper detection, config editing, leak detection and retrieval. **Independent AI-assisted audit: pending.** | Superseded by beta.2; has the S1 and S2 defects below. Do not deploy. |

## 0.1.0-beta.2 findings

Both were measured against beta.1 at `power=observe` with the shipped code,
not inferred from a model. The probe receipt is
`receipts/audit/20261128-classifier-probe.txt`.

| ID | Severity | Finding | Fix | Test that proves it closed |
|---|---|---|---|---|
| S1 | Critical | The classifier did not split on a bare `&` and did not reject `(`, `)`, backticks, `$(`, `${` or braces. A command starting with an allowlisted word was classified read-only while the trailing command ran as root inside the read profile (`/bin/sh -c "<whole string>"`). | Fix commit `4685418`. `internal/policy/classify.go` now splits on `&` and refuses background execution, is quote-aware, rejects unquoted metacharacters and command/parameter substitution, fails closed on unparseable input, refuses `VAR=value cmd` and absolute paths outside trusted binary directories, and removes `sort`, `man` and `xargs` from the read allowlist. | `TestClassifyBypassClosed`, `TestClassifyLegitimateReadsUnchanged`, `TestClassify` |
| S2 | Critical | The read profile granted `CAP_DAC_READ_SEARCH`; the broker hidden list did not cover `/root`, `/home`, the whole `/etc/ssh` tree or `sudoers`, so `cat /root/.ssh/id_rsa` was read as root and returned to the model. | Fix commit `4685418`. `internal/broker/exec.go` drops the capability, sets `IPAddressDeny=any` and restricts address families; `internal/policy/policy.go` and the packaged agent unit hide `/root`, `/home`, `/etc/ssh`, `/etc/sudoers`, `/etc/sudoers.d` and `/var/lib/ember/*/keys`. | `TestBuiltinHiddenCoversCredentials`, `TestReadProfileHardening`, `TestAgentUnitHidesSensitivePaths` |
| A1 | Medium | Concurrent root-CLI and broker writers could reuse the same in-memory seq/prev, and `Verify` reported a fork as generic tampering. | Fix commit `4685418`. `internal/audit/audit.go` holds an exclusive `flock` across read-tail, append and `fsync`, and reports duplicate seq/prev separately. | `TestConcurrentAppend`, `TestDuplicatePrevDistinguished`, `TestChain` |

The independent AI-assisted audit for beta.2 is still **pending**. The rows
above are maintainer-run regression evidence, not a substitute for that review.

**Residual risk (not closed in beta.2).** The read profile still runs as root.
Mount-namespace hiding covers `/root` and the other named paths, but a root
process can still follow a `/proc/<pid>/root` magic link into another root
process's mount namespace and reach the host `/root` that way. The measured
direct reads (`cat /root/.ssh/id_rsa`, `/home`, `/etc/ssh`, sudoers) are closed.
Closing the magic-link path needs UID separation (`PrivateUsers=`) or an
equivalent systemd feature; that would break root-only read commands such as
`dmidecode`, `smartctl`, and parts of `iptables`/`docker`, so it is not a
drop-in beta.2 change. Treat it as the next hardening item.

## How to reproduce a build

```sh
git clone https://github.com/CrystalRockMarket/ember && cd ember
git checkout v0.1.0-beta.2
VERSION=0.1.0-beta.2 ./scripts/build-release.sh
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
