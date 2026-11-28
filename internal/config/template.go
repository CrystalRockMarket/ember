package config

// Template is written to /etc/ember/ember.toml by `ember init`.
// Every option is documented here so this file is the config reference.
const Template = `# ─────────────────────────────────────────────────────────────────────
#  Ember by Kituwa — configuration          /etc/ember/ember.toml
#  Change values with "sudo ember power ..." / "sudo ember tune ..."
#  or edit this file and run "sudo ember reload".
#  Secrets (API key, SMTP password) live in /etc/ember/secrets.env.
# ─────────────────────────────────────────────────────────────────────

[agent]
name = "Ember"

# POWER LEVEL — how much Ember may change on this machine.
#   observe   read-only. Watches, explains, reports. Changes nothing.
#   advise    read-only + proposes fixes; a human approves each one.
#   maintain  routine self-healing: restart failed services, stop runaway
#             processes, clean caches, apply security updates (per
#             patch_aggression). Anything else needs approval.
#   admin     runs most admin commands itself. Destructive commands
#             (rm -r, dd, purge, firewall resets...) still need approval.
#   full      top-down control. Only the hard safety denylist and your
#             locks still apply. Use on machines you can rebuild.
power = "{{POWER}}"

# How often Ember samples the system (seconds).
interval_seconds = 30

# Processes Ember will never kill or renice.
protected_processes = ["systemd", "sshd", "systemd-journald", "systemd-logind", "dbus-daemon", "ember", "init", "containerd", "dockerd"]

# Always hide /etc/shadow, /etc/gshadow, SSH host private keys and
# Ember's own secrets from anything Ember runs. Leave this on.
hide_builtin = true

[temperament]
# How eagerly to patch.
#   conservative  report available updates, never install on its own
#   balanced      install SECURITY updates inside the maintenance window
#   aggressive    install security updates as soon as they appear
patch_aggression = "{{PATCH}}"

# How hard to push back on misbehaving processes.
#   cautious   alert only
#   balanced   restart the owning service of a leaking/runaway process
#   assertive  renice, then restart, then kill if it keeps going
remediation = "{{REMEDIATION}}"

# Reboots (e.g. after kernel updates).  never | window | asap
# Reboots also require power = "admin" or "full".
reboot = "never"

# Local time window for disruptive work (crosses midnight is fine).
maintenance_window = "03:00-04:30"

# How Ember talks to you.  terse | friendly
tone = "friendly"

[llm]
enabled = true
# DeepSeek is OpenAI-compatible. The fast model handles routine work;
# the strong model is used for tricky decisions.
base_url = "https://api.deepseek.com"
fast_model = "deepseek-flash"
strong_model = "deepseek-v4-pro"
#   auto    fast model decides when to call in the strong model
#   never   always fast      always   always strong (costs more)
escalate = "auto"

# Optional local fallback via Ollama (see "ember local assess").
local_url = "http://127.0.0.1:11434"
local_model = ""
prefer_local = false

# Spending guard: maximum model calls per hour for background work.
max_calls_per_hour = 60
timeout_seconds = 120

[rag]
# Optional embeddings model served by local Ollama, e.g. "nomic-embed-text".
# Empty = keyword (BM25) search only, which works well for Linux docs.
embed_model = ""
top_k = 6

[watch]
cpu_runaway_percent = 90      # a single process above this...
cpu_runaway_minutes = 5       # ...for this long is "runaway"
leak_mb_per_hour = 50         # steady RSS growth above this = possible leak
leak_window_minutes = 60      # how much history the leak detector needs
memory_critical_percent = 95  # system RAM in use that counts as critical
disk_warn_percent = 85
disk_critical_percent = 95
load_per_core_warn = 2.0
ssh_fail_threshold = 25       # failed SSH logins per 10 minutes
ignore_processes = []

[mail]
enabled = {{MAIL_ENABLED}}
host = "{{MAIL_HOST}}"
port = {{MAIL_PORT}}
security = "{{MAIL_SECURITY}}"   # starttls | tls | none
username = "{{MAIL_USER}}"
from = "{{MAIL_FROM}}"
to = [{{MAIL_TO}}]
report_time = "23:30"         # nightly report, local time
min_severity = "high"         # emails immediately at this severity or above
`
