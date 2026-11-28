# Power, temperament and locks

Ember's behaviour is set by three independent dials:

- **Power**: *what* Ember may change.
- **Temperament**: *how eagerly* it uses that power.
- **Locks**: *where* it may never look.

## Power levels in detail

| Action | observe | advise | maintain | admin | full |
|---|:-:|:-:|:-:|:-:|:-:|
| Read-only commands, logs, files (outside locks) | ✓ | ✓ | ✓ | ✓ | ✓ |
| Restart / reload / start a service | — | ask | ✓ | ✓ | ✓ |
| Stop a service | — | ask | ask | ✓ | ✓ |
| TERM / renice a process (not protected) | — | ask | ✓ | ✓ | ✓ |
| KILL a process | — | ask | ask | ✓ | ✓ |
| `apt-get clean`, journal trim | — | ask | ✓ | ✓ | ✓ |
| Install security updates | — | ask | ✓¹ | ✓¹ | ✓¹ |
| Full `apt upgrade` | — | ask | ask | ✓ | ✓ |
| Arbitrary changing commands | — | ask | ask | ✓ | ✓ |
| Destructive commands (rm -r, dd, purge, firewall reset, docker prune…) | — | ask | ask | ask | ✓ |
| Reboot | — | ask | ask | ✓² | ✓² |
| Hard denylist (see SECURITY.md) | ✗ | ✗ | ✗ | ✗ | ✗ |
| Anything touching a locked path | ✗ | ✗ | ✗ | ✗ | ✗ |

**ask** means the action is queued as a proposal (`ember pending`) or, in `sudo ember chat`, shown to you for a yes/no. At `observe`, nothing is proposed. Changes are refused and explained.

¹ Subject to `patch_aggression`: `conservative` always asks.
² Subject to `reboot`: `never` asks; `window` only inside the maintenance window; `asap` any time.

Protected processes (`protected_processes` in the config: `systemd`, `sshd`, `journald`, `dbus`, Ember itself, `containerd`, `dockerd`…) are never signalled or reniced.

## Temperament in detail

**patch_aggression**
- `conservative`: lists pending updates in the report; never installs.
- `balanced`: installs **security** updates once a day inside the maintenance window (uses `unattended-upgrade` when present).
- `aggressive`: installs security updates within ~2 hours of them appearing.
- Ember never upgrades **itself**. Its own files are read-only inside its sandbox, so it holds the `ember` package during upgrades. Update Ember yourself with `sudo apt upgrade`.

**remediation** applies to Ember's built-in first-aid rules, which run before any AI involvement:
- `cautious`: only failed services are restarted, plus disk clean-up at critical levels. Everything else is alert-only.
- `balanced`: a leaking or memory-exhausting process gets its **owning systemd service** restarted. Runaway CPU gets reniced.
- `assertive`: as balanced. A process with no service owner may be sent TERM, and a runaway that persists across two checks gets its service restarted (or TERM).

**Failed services** are restarted at most 3 times in 24 hours. After that, Ember leaves the service for you and says so.

**reboot**: `never` · `window` · `asap`. Needs power `admin` or `full`.

**escalate**: `auto` lets the fast model call the senior model when it judges the situation risky or unclear. Critical events always go to the senior model. `never` and `always` do what they say.

**tone**: `friendly` or `terse`.

## Locks

```sh
sudo ember lock add /srv/client-data
sudo ember lock add /srv/vault --sealed
sudo ember lock list
sudo ember lock verify
sudo ember lock remove /srv/client-data
```

- Paths are canonicalised (symlinks resolved), so a different spelling can't dodge the lock.
- System directories that Ember or the OS needs (`/`, `/etc`, `/usr`, `/var`, `/var/lib/ember`…) can't be locked. Lock a subdirectory instead.
- Adding or removing a lock restarts the agent so its mount namespace updates, then runs `verify`.

### Sealed locks (encryption)

For data that must stay unreadable even to full root:

```sh
sudo apt install gocryptfs
sudo gocryptfs -init /srv/vault.cipher
sudo mkdir /srv/vault && sudo gocryptfs /srv/vault.cipher /srv/vault   # work with plaintext
sudo fusermount -u /srv/vault                                         # done: unmount
sudo ember lock add /srv/vault.cipher --sealed
sudo ember lock verify          # checks: ciphertext only, plaintext not mounted
```

Or with a LUKS device: `sudo ember lock add /dev/sdb1 --sealed`. Verification fails while the device is open. Keep the passphrase or key file **off this server**.
