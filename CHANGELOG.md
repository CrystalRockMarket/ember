# Changelog

## 0.1.0-beta.2 — 2026-11-28
Security release. Two privilege-boundary defects in 0.1.0-beta.1 are fixed.
- **S1 — separator bypass.** The classifier did not split on a bare `&` and did not reject `(`, `)`, backticks, `$(`, `${` or braces. A command starting with an allowlisted word could be classified read-only while a trailing command ran as root in the read profile. The classifier now splits on `&` and refuses background execution, is quote-aware, rejects the metacharacters above, fails closed on unparseable input, refuses environment assignments and untrusted absolute paths in read commands, and removes `sort`, `man` and `xargs` from the read allowlist.
- **S2 — root-only secrets readable.** The read profile granted `CAP_DAC_READ_SEARCH` and did not hide `/root`, `/home`, the whole `/etc/ssh` tree or `sudoers`. The read profile now has an empty capability set, `IPAddressDeny=any` plus restricted address families, and a built-in hidden list covering `/root`, `/home`, `/etc/ssh`, `/etc/sudoers`, `/etc/sudoers.d` and `/var/lib/ember/*/keys`; the packaged agent unit hides the same set.
- The audit log now holds a cross-process `flock` across read-tail, append and `fsync`, and `ember audit verify` distinguishes a duplicate prev/seq from tampering.
- New `ember policy check "command"` shows the decision without executing anything.
- Tests added for every bypass string, legitimate read commands, sandbox properties, hidden paths, duplicate-prev detection and concurrent appends.
- Independent AI-assisted audit for this version: **pending**.

## 0.1.0-beta.1 — 2026-11-28
First public beta.
- Agent (unprivileged) + broker (root) architecture with kernel-enforced command sandbox
- Power levels observe → full, temperament knobs, approval queue
- Hide and sealed locks with live verification and audit attestations
- Monitors: runaway CPU, memory-leak trend detection, memory/disk/load, failed units, SSH brute force, security drift (ports, accounts, persistence, setuid), pending updates and reboots
- DeepSeek fast/senior models with automatic escalation, Ollama local fallback with hardware-based recommendation
- Documentation library (BM25 + optional embeddings) with citations
- Email alerts and nightly report with patch notes; hash-chained audit log
- Animated terminal UI built from the Ember mark
