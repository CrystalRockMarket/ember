<p align="center"><img src="docs/assets/ember-lockup-dark.svg" alt="Ember by Kituwa" width="420"></p>

<p align="center"><b>An AI systems administrator for Ubuntu Server.</b><br>
Open source · fully inspectable · <b>beta</b></p>

---

> **Beta software. Use responsibly.** Whenever you give an AI access to a server,
> hope for the best and prepare for the worst. Have backups, **test your restore
> routine**, start on a VM or a machine you can rebuild, and raise Ember's power
> level gradually. Ember is provided under the MIT license with no warranty.

## What Ember is

Ember is a command-line agent that lives on an Ubuntu server and looks after it:

- **Watches** processes, memory, disks, load, services, logins, open ports, accounts, scheduled jobs and setuid files.
- **Catches trouble early:** runaway processes, steady memory leaks (by fitting a trend line to each process's memory use), full disks, failed services, brute-force SSH attempts, and the changes attackers leave behind.
- **Explains and fixes** within the power you give it, from read-only *observe* up to *full* control.
- **Emails you** when something needs a human, and sends a **nightly report**: what happened, what it did, what changed (patch notes from apt), security drift, and anything waiting for your approval.
- **Patches** security updates as eagerly as you tell it to.
- **Knows Linux.** It is grounded on a documentation library you give it (RAG), and cites what it used.
- **Keeps a tamper-evident audit log** of every action it requests, allowed or not.

The brain is DeepSeek (`deepseek-flash` for routine work; it calls in `deepseek-v4-pro` for tricky decisions). An optional local [Ollama](https://ollama.com) model works as an offline fallback, and Ember recommends one sized to your hardware.

## Quick start

```sh
curl -fsSL https://ember.kituwa.com/install.sh | sudo sh   # or: sudo apt install ./ember_*.deb
sudo ember init        # key, power level, temperament, email, locks
sudo ember start
ember status
sudo ember chat
```

Testing today? Follow **[docs/QUICKSTART.md](docs/QUICKSTART.md)**. It covers a VM snapshot and scenarios that trigger each detector on purpose.

## How it works

```
        you ──► sudo ember chat / scan · ember status    (CLI)
                              │
  ┌───────────────────────────▼────────────────────────────┐
  │ ember-agent   (user "ember", no root, sandboxed unit)  │
  │  monitors → events → first-aid rules → DeepSeek + tools│
  │  docs library (RAG) · nightly report · email           │
  └───────────────────────────┬────────────────────────────┘
               every action is a request over a unix socket
  ┌───────────────────────────▼────────────────────────────┐
  │ ember-broker  (root, small, auditable)                 │
  │  checks caller uid → re-reads /etc/ember itself →      │
  │  policy decision → systemd-run sandbox → audit log     │
  └────────────────────────────────────────────────────────┘
```

- The **agent never runs as root.** It can't edit its own config, raise its own power, or approve its own requests. Approval only counts when it comes from root (you, at the terminal).
- **Read-only commands** run in a kernel-enforced read-only sandbox, so even a misjudged "read" can't write to the system.
- **Locked paths** are removed from view by the kernel for the agent and for every command Ember runs. `ember lock verify` proves it by probing from inside those sandboxes.
- A **hard denylist** applies at every power level. Examples: wiping disks, `rm -rf /`, touching Ember itself, editing cron/sudoers/systemd units, escaping the sandbox.

See **[SECURITY.md](SECURITY.md)** for the full threat model, including what locks can and can't guarantee.

## Power levels

| Level | What Ember may do on its own |
|---|---|
| `observe` | Nothing. Watches, explains, reports. **Default.** |
| `advise` | Nothing, but proposes fixes you approve with `sudo ember approve ID`. |
| `maintain` | Routine self-healing: restart failed services, renice/stop runaway processes, clean caches, install security updates. |
| `admin` | Most admin commands. Destructive ones (recursive deletes, purges, firewall resets, reboots outside policy) still need you. |
| `full` | Everything except the hard denylist and your locks. For machines you can rebuild. |

`ember power` shows the levels and `sudo ember power maintain` changes the level. Details are in [docs/PERMISSIONS.md](docs/PERMISSIONS.md).

## Temperament

Once Ember has power, tune how it uses it with `sudo ember tune KNOB VALUE`:

| Knob | Values |
|---|---|
| `patch` | `conservative` (report only) · `balanced` (security updates in the maintenance window) · `aggressive` (as soon as they appear) |
| `remediation` | `cautious` (alert) · `balanced` (restart the owning service) · `assertive` (renice → restart → stop) |
| `reboot` | `never` · `window` · `asap` (also needs `admin`+) |
| `window` | maintenance window, e.g. `03:00-04:30` |
| `tone` | `friendly` · `terse` |
| `escalate` | `auto` (fast model decides when to call the senior model) · `never` · `always` |

## Locks: parts of the machine Ember must never see

```sh
sudo ember lock add /srv/client-data        # hidden by the kernel
sudo ember lock add /srv/vault --sealed     # encrypted (gocryptfs/LUKS) and verified locked
sudo ember lock verify                      # prove it, with an attestation in the audit log
```

## Teaching Ember Linux (RAG)

You don't *train* the model. You give it a library it can look things up in. Collect docs, then:

```sh
sudo ember docs ingest /srv/ember-docs /usr/share/man
ember docs search "limit restarts of a crashing service"
```

The full guide is **[docs/RAG-GUIDE.md](docs/RAG-GUIDE.md)**: what to collect, how to convert it, how to test it, and when (rarely) fine-tuning would make sense.

## Commands

```
sudo ember init | start | stop | restart | reload
ember status | chat | ask "…" | scan [--deep]
ember power [LEVEL] · ember tune [KNOB VALUE]
ember lock list | add PATH [--sealed] | remove PATH | verify
ember pending · sudo ember approve|reject ID
ember docs ingest DIR… | search "…" | stats
ember local assess | install [MODEL]
ember events [--today] · ember report [--send] · ember audit tail|verify · ember mail test
ember demo
```

## Files

| Path | What |
|---|---|
| `/etc/ember/ember.toml` | configuration (documented inline) |
| `/etc/ember/secrets.env` | DeepSeek key, SMTP password (root:ember 0640) |
| `/etc/ember/locks.conf` | locked paths |
| `/var/lib/ember/` | events, reports, docs library, baseline, proposals |
| `/var/log/ember/audit.jsonl` | hash-chained audit log |

## Open source, inspectable, audited

Ember is MIT-licensed and written in Go with **no third-party dependencies** (standard library only). The whole codebase is small enough for one person to review. That keeps the attack surface small and makes it simpler to package for Debian and Ubuntu.

Each release goes through an AI-assisted security review using the strongest model the project can afford, plus human review. Findings are published in **[docs/AUDIT.md](docs/AUDIT.md)**. The audit status of the current beta is recorded there. Read it before trusting a version.

Data note: when Ember uses DeepSeek, the commands it runs and their output (logs, process lists) are sent to DeepSeek's API. Lock anything sensitive, or use a local model (`prefer_local = true`) to keep everything on the machine.

## Building

```sh
make test          # vet + unit tests
make build         # ./ember
make release       # dist/: .deb (amd64, arm64), tarballs, SHA256SUMS
make dev           # run unprivileged under ./.dev (no systemd sandbox)
```

The roadmap to the Ubuntu and Debian archives is in [docs/PACKAGING.md](docs/PACKAGING.md).

## License

MIT © 2026 Kituwa. "Ember" and the seven-wall mark are Kituwa brand assets.
