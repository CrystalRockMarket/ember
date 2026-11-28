# Quick start: testing Ember today

Use a VM or a server you can rebuild. **Take a snapshot first.**

## 1. Install

From the release files (the `.deb` for your CPU):

```sh
sudo apt install ./ember_0.1.0~beta2_amd64.deb
```

Or from the website once it's live:

```sh
curl -fsSL https://ember.kituwa.com/install.sh | sudo sh
```

The package creates the `ember` system user, installs `ember-agent` and `ember-broker`, and **starts nothing** until you've set it up.

## 2. Set up

```sh
sudo ember init
```

You'll be asked for:

- your **DeepSeek API key** (stored in `/etc/ember/secrets.env`, root:ember 0640);
- the **power level**. Start with `observe`;
- **temperament**: how eagerly to patch and how firmly to handle misbehaving processes;
- **email**: your SMTP server (STARTTLS on 587, TLS on 465, or a local relay), who to send to, and when to send the nightly report;
- **paths to lock**: anything Ember must never see.

It sends a test email and starts Ember if you say so.

```sh
ember status
sudo ember lock verify      # if you locked anything
sudo ember scan                  # a full health and security sweep, right now
sudo ember chat                  # talk to it
```

## 3. Give it a library

```sh
sudo ember docs ingest /srv/ember-docs /usr/share/man
```

See [RAG-GUIDE.md](RAG-GUIDE.md).

## 4. Watch it work

```sh
journalctl -fu ember-agent          # live log
ember events                        # what it noticed
sudo ember audit tail               # every action it asked for, and the verdict
ember report                        # today's report, now
```

## 5. Make trouble on purpose

Each scenario exercises one detector. Raise power to `maintain` for the self-healing ones: `sudo ember power maintain`.

| Try | What Ember should do |
|---|---|
| `sudo systemctl kill -s KILL cron` (or any service with `Restart=no`) | notices the failed unit within 5 min; at `maintain` restarts it (max 3/day) |
| `yes > /dev/null &` | after `cpu_runaway_minutes` flags a runaway process; at `maintain` renices it |
| the leak script below | after the leak window, flags a steady memory leak (+MB/h with fit quality) |
| `fallocate -l 20G /var/tmp/big` (size to push past 95%) | disk critical; at `maintain` cleans apt cache and trims the journal, then emails you |
| `python3 -m http.server 8099 &` | on the next drift check (every 6 h, or now with `sudo ember scan`) reports a new listening socket |
| `sudo useradd -m testuser -s /bin/bash` | flags a new login-capable account (high) |
| `echo '* * * * * root true' \| sudo tee /etc/cron.d/test` | flags new persistence |

Leak script (grows ~10 MB every 20 s, about 1.8 GB/h; stop it with Ctrl-C):

```sh
python3 - <<'PY'
import time
hog = []
while True:
    hog.append(b'x' * 10_000_000)   # touched memory, so RSS really grows
    time.sleep(20)
PY
```

For faster tests, shorten the windows temporarily in `/etc/ember/ember.toml` and run `sudo ember reload`:

```toml
[watch]
cpu_runaway_minutes = 1
leak_window_minutes = 10
leak_mb_per_hour = 20
```

Clean up afterwards (`kill %1`, `rm /var/tmp/big`, `sudo userdel -r testuser`, `sudo rm /etc/cron.d/test`).

## 6. Approvals

At `advise` (or for destructive actions at `admin`), Ember queues proposals instead of acting:

```sh
ember pending
sudo ember approve 3
sudo ember reject 4
```

In `sudo ember chat`, Ember shows a box with the exact command, why it wants it, and the risk, then asks `Run it? [y/N]`.

## 7. Turning it off

```sh
sudo ember stop                # stop both services
sudo apt remove ember          # uninstall (config kept)
sudo apt purge ember           # remove config and state (the audit log in /var/log/ember is kept)
```

## Dev mode (no root, no systemd)

To hack on Ember itself:

```sh
make dev                                   # builds and sets up under ./.dev
EMBER_ROOT=$PWD/.dev ./ember scan
EMBER_ROOT=$PWD/.dev ./ember chat
```

In dev mode, commands run **without** the sandbox, and Ember says so in the audit log.
