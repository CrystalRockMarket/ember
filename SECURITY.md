# Ember security model

Ember gives an AI the ability to act on a server. This document explains what stops it from doing the wrong thing, and what does **not**. Read it before raising Ember above `observe`.

> **Hope for the best, prepare for the worst.** No safeguard here replaces backups you have actually restored from. Start on a VM snapshot, read a few nightly reports, then raise the power level one step at a time.

## Design principles

1. **The model is never the security boundary.** Every decision about what may run is made by deterministic code (the `policy` package) in a separate root process (the broker), not by the AI. A confused or manipulated model can only *ask*.
2. **Least privilege by default.** Ember installs at `observe` (read-only).
3. **The agent cannot promote itself.** Its config, its locks, its binary, its units and its audit log are all outside its reach.
4. **Everything is recorded.** Every request, allowed, refused or queued, goes into a hash-chained audit log.
5. **Small and dependency-free.** Go standard library only, so there is no third-party supply chain to trust.

## Components and privileges

| Component | Runs as | Can | Cannot |
|---|---|---|---|
| `ember-agent` | user `ember`, `NoNewPrivileges`, empty capability set, `ProtectSystem=strict` | read `/proc`, logs (groups `adm`, `systemd-journal`), its own state in `/var/lib/ember`; talk to the broker | write anywhere else, see `/root`, `/etc/shadow` or your locked paths, gain privileges |
| `ember-broker` | root | evaluate requests and run allowed ones in a sandbox | accept approvals from anyone but root; run anything unsandboxed (it refuses if `systemd-run` is unavailable) |
| `ember` CLI | you | with `sudo`: approve proposals, change power, manage locks | — |

The broker identifies callers with `SO_PEERCRED` (kernel-supplied uid), and accepts only root and `ember`. A request's `approved` flag is honoured **only** when the caller is root. The broker re-reads `/etc/ember/ember.toml` and `locks.conf` on every request, so the agent can't feed it a different policy.

## The command sandbox

Every command Ember runs goes through `systemd-run` as a transient unit:

- **Read-only commands** (classified from an allowlist of commands and arguments) get `ProtectSystem=strict`, `ProtectHome=read-only`, `PrivateDevices`, `PrivateTmp`, `ProtectKernelTunables/Modules`, `ProtectClock`, `NoNewPrivileges` and an **empty capability set** (no `CAP_DAC_READ_SEARCH`). A system-call filter blocks mount, reboot, module, swap, raw I/O, clock and signal syscalls. `RestrictAddressFamilies` keeps Unix sockets and netlink for `systemctl`/`ip`/`ss`, while `IPAddressDeny=any` blocks all IP traffic, so a misjudged read cannot exfiltrate. If the classifier is ever wrong about a command being read-only, the kernel still won't let it write.
- **Changing commands** see `/etc/ember`, `/usr/bin/ember`, `/var/lib/ember`, `/var/log/ember` and Ember's unit files **read-only**. Below `full`, they also lose `CAP_SYS_ADMIN`, `CAP_SYS_MODULE`, `CAP_SYS_RAWIO`, `CAP_SYS_BOOT` and friends, and the mount/module/reboot syscalls.
- **All commands** have your locked paths and a built-in credential set replaced by an inaccessible placeholder through `InaccessiblePaths=`: `/root`, `/home`, `/etc/ssh` (whole tree), `/etc/sudoers`, `/etc/sudoers.d`, `/var/lib/ember/*/keys`, plus (unless `hide_builtin` is off) `/etc/shadow`, `/etc/gshadow`, SSH host private keys and Ember's own secrets. The agent unit hides the same unconditional set.
- Every command has a hard runtime limit.

The classifier rejects unparseable shell input rather than guessing. It splits on `;`, `&&`, `||`, `|`, a bare `&` and newline, is quote-aware, and refuses unquoted `(`, `)`, `{`, `}` and command/parameter substitution (`` ` ``, `$(`, `${`). A bare `&` (background execution) is split out and refused in the read profile; `&>` and `>&` redirections are still allowed when they point at `/dev/null` or a file descriptor. An environment assignment before the command (`PATH=... cmd`) or an absolute path outside the trusted binary directories is not treated as a read.

## The hard denylist (every power level, approval or not)

Wiping or formatting disks, `rm -rf /`, fork bombs, editing Ember's config, binary or services, stopping Ember, `systemd-run`, `nsenter`, `unshare`, `chroot`, raw D-Bus calls, changing the root password, and touching SSH host keys. Commands that *write* to cron, sudoers, systemd unit directories, `authorized_keys` or the audit log are also refused. Those are the routes by which code could run outside Ember's sandbox or erase its record. See `internal/policy/classify.go`.

## Locks: what they guarantee

| Lock | Enforced by | Holds against | Limits |
|---|---|---|---|
| `hide` | kernel mount namespaces (`InaccessiblePaths=`) on the agent unit and on every sandboxed command | the agent process; every command Ember runs at `observe`–`maintain` (they can't run arbitrary commands at all); at `admin`/`full`, every command Ember runs **directly** | At `admin`/`full`, Ember can change system configuration. The denylist blocks the known ways to get code running outside the sandbox (cron, systemd units, sudoers, `systemd-run`, `at`), but a sufficiently creative root-level command could still find another. Treat `hide` as a strong guardrail, not a mathematical guarantee, at those levels. |
| `sealed` | encryption | everything, including full root | The data is only safe while it stays encrypted. Ember verifies that the cipher directory or LUKS device is **not unlocked**. Keep the key off the server. |

`sudo ember lock verify` proves each lock from independent angles:

1. Ember's policy refuses commands that name the path.
2. A probe runs **inside the live agent's mount namespace, as the agent's user** (via `nsenter`) and confirms it can't read the real contents.
3. A probe runs **through the real command sandbox, as root**, and confirms the same.
4. For sealed locks, it confirms the data is ciphertext and the plaintext isn't mounted or opened.

The real contents are fingerprinted (SHA-256 of names / first 64 KiB) outside the sandbox and compared with what each probe sees. Results, with fingerprints, are written to the audit log. If a check can't be run live (e.g. the agent is stopped), the lock is reported as *configured, not live-tested*, never as proven.

## The audit log

`/var/log/ember/audit.jsonl` is written only by root (the broker and CLI). Each entry includes the SHA-256 of the previous entry. Appends hold an exclusive `flock` across read-tail, write and `fsync`, so the broker and the root CLI cannot emit the same sequence number or previous hash. `ember audit verify` recomputes the chain and names the first line that was edited or removed; it reports a duplicate sequence or duplicate previous hash separately from tampering. This makes tampering **evident**, not impossible. A root attacker could rewrite the entire file consistently. Ship the log off-box (e.g. with rsyslog or your log stack) if you need stronger guarantees.

## 0.1.0-beta.2 security note

Beta.1 had two privilege-boundary defects, both fixed in beta.2:

- **S1 — separator bypass.** The classifier did not split on a bare `&` and did not reject `(`, `)`, backticks, `$(`, `${` or braces. A command starting with an allowlisted word could therefore be classified read-only while a trailing command ran in the root read profile. Beta.2 splits on `&`, rejects those metacharacters, fails closed on unparseable input, and removes `sort`, `man` and `xargs` from the read allowlist.
- **S2 — root-only secrets readable.** The read profile granted `CAP_DAC_READ_SEARCH` and the hidden list did not cover `/root`, `/home` or the whole `/etc/ssh` tree, so `cat /root/.ssh/id_rsa` could be returned to the model. Beta.2 drops the capability, hides the credential paths in the broker and the agent unit, and denies IP egress in the read profile.

`sudo ember policy check "command"` shows the decision without running anything. These findings and their tests are recorded in [docs/AUDIT.md](docs/AUDIT.md). The independent AI-assisted audit for beta.2 remains **pending**.

## Prompt injection

Ember reads logs, file contents and command output. All of these can contain text written by an attacker (for example a crafted username in an SSH log line) that tries to instruct the model. Mitigations:

- Policy enforcement is independent of the model, so injected instructions can't exceed the power level, the denylist or the locks.
- The system prompt tells the model to treat signs of compromise as evidence to report, not to "clean up".
- On internet-facing servers, stay at `observe`, `advise` or `maintain` until you've watched Ember's behaviour for a while.

## Data leaving the machine

With DeepSeek configured, Ember sends prompts containing command output, log excerpts and process lists to `api.deepseek.com`. Don't let Ember read data you aren't allowed to send to a third party. Lock those paths, or set `prefer_local = true` with a local Ollama model so nothing leaves the server. Emails go only to your SMTP server.

## Zero-days

No tool can promise protection against unknown vulnerabilities, and Ember doesn't. It shortens your exposure by installing security updates quickly (per `patch_aggression`). It also raises the alarm on what exploitation usually leaves behind: new accounts, new setuid binaries, new persistence (cron, units, sudo rules), new listening ports, brute-force bursts.

## Reporting a vulnerability

Please report privately through **GitHub Security Advisories** on `CrystalRockMarket/ember` ("Report a vulnerability"). Don't open a public issue. You'll get an acknowledgement within 72 hours.
