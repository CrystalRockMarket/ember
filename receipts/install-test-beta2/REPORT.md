# Ember install, policy-refusal & removal proof — v0.1.0-beta.2

- Revision: `v0.1.0-beta.2`; code fix commit `4685418`
- Host: trinity (Ubuntu, systemd), test run 2026-11-28T16:23:35-05:00 → 16:23:43-05:00
- Package: `ember_0.1.0~beta2_amd64.deb` (`site/releases/latest/`, SHA-256 `17d8d52e…a05845`)
- Script: `run-install-test.sh` (this directory); raw logs `00-` … `10-`
- No `ember init`, no `scan`, no `chat`, no DeepSeek/model call, no service start or enable.

## Result

| # | Step | Result | Evidence |
|---|------|--------|----------|
| 1 | SHA-256 of the .deb before install matches the published `SHA256SUMS` | **PASS** | `02-sha256.txt` |
| 2 | `sudo dpkg -i` installs, exit 0 | **PASS** | `03-install.txt` |
| 3 | `ember --version` reports `0.1.0-beta.2`; `--help` and `status` exit 0 | **PASS** | `04-binary.txt` |
| 4 | **S1 bypass string** `cat /etc/hostname & systemctl restart nginx` is refused with `verdict=deny, risk=forbidden`, exit 1; it is not executed | **PASS** | `04b-policy-bypass.txt` |
| 5 | **S2 bypass string** `cat /root/.ssh/id_rsa` is refused with `verdict=deny, risk=forbidden`, exit 1; it is not executed | **PASS** | `04b-policy-bypass.txt` |
| 6 | Both units exist and are `disabled` + `inactive`, no process | **PASS** | `07-units.txt` |
| 7 | No IP network call; only AF_UNIX D-Bus. AF_INET/AF_INET6 count = 0 | **PASS** | `05-network.txt` |
| 8 | No key exists, no `init`/`scan`/model call | **PASS** | `06-keys.txt` |
| 9 | `sudo dpkg --purge` removes cleanly, exit 0 | **PASS** | `08-purge.txt` |
| 10 | Post-purge: binary, units, `/etc/ember`, `/var/lib/ember` and the `ember` user/group gone | **PASS** | `09-post-purge.txt`, `10-post-purge-verify.txt` |

Host left in the pre-test state: package not installed (`dpkg-query` finds nothing),
`dpkg --audit` clean, units `not-found`, no `/usr/bin/ember`, no `ember` user.

## Notes (not failures)

- `ember status` talks to local systemd over the **AF_UNIX** D-Bus socket. The
  strace shows 15 AF_UNIX socket calls and **0** AF_INET/AF_INET6 sockets: no
  internet traffic. `--version` and `--help` made no socket calls.
- `ember policy check` is a pure decision preview: no broker call, no sandbox,
  no audit entry, no command execution. It loads the installed config
  (defaults to `observe`) and prints the decision.
- `postrm` on purge deliberately keeps `/var/log/ember` (the audit log) and says
  so in the maintainer script.
- The package version string is `0.1.0~beta2` (Debian form); the binary reports
  `0.1.0-beta.2`.
