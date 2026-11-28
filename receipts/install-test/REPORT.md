# Ember install & removal proof — v0.1.0-beta.1

- Revision: tag `v0.1.0-beta.1` (commit `17c46cec8db13995c3fd53caa85cd33929efa495`)
- Host: trinity (Ubuntu, systemd), test run 2026-11-28T15:50:30-05:00 → 15:50:49-05:00
- Package: `ember_0.1.0~beta1_amd64.deb` (from the delivered zip, `site/releases/latest/`)
- Script: `run-install-test.sh` (this directory); raw logs `00-` … `10-`
- No `ember init`, no `scan`, no `chat`, no DeepSeek/model call, no service start or enable.

## Result

| # | Step | Result | Evidence |
|---|------|--------|----------|
| 1 | SHA-256 of the .deb before install, matches delivered `SHA256SUMS` | **PASS** | `02-sha256.txt` |
| 2 | `sudo dpkg -i` installs, exit 0 | **PASS** | `03-install.txt` |
| 3 | `ember --version`, `ember --help`, `ember status` all run (exit 0) | **PASS** | `04-binary.txt` |
| 4 | Both units exist and are `disabled` + `inactive`, no process | **PASS** | `07-units.txt` |
| 5 | No network call, no key used, no `init`/`scan`/model call | **PASS** | `05-network.txt`, `06-keys.txt` |
| 6 | `sudo dpkg --purge` removes cleanly, exit 0 | **PASS** | `08-purge.txt` |
| 7 | Post-purge: binary, units, /etc/ember, /var/lib/ember and the `ember` user/group gone | **PASS** | `09-post-purge.txt`, `10-post-purge-verify.txt` |

Host left in the pre-test state: package not installed (`dpkg-query` finds nothing),
`dpkg --audit` clean, units `not-found`, no `ember` user.

## Notes (not failures)

- `ember status` (documented read-only command, QUICKSTART step 2) talks to the local
  systemd over the D-Bus **AF_UNIX** socket to report unit state. The strace shows
  12 `AF_UNIX` socket calls and **0** `AF_INET`/`AF_INET6` sockets: no internet
  traffic. `--version` and `--help` made no socket calls at all.
- `postrm` on purge deliberately keeps `/var/log/ember` (the audit log) and says so in
  the maintainer script. Here it is an empty directory (`10-post-purge-verify.txt`);
  everything else the package created is removed.
- The package version string is `0.1.0~beta1` (Debian form); the binary and tag
  report `0.1.0-beta.1`.
- `09-post-purge.txt` printed `binary: /usr/bin/ember` because bash had cached the
  path in its command hash; the fresh-shell re-check in `10-post-purge-verify.txt`
  proves `/usr/bin/ember` is absent. The original log is kept as-is.
