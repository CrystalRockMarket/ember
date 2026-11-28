#!/bin/bash
# Ember 0.1.0-beta.1 install/purge proof — run on trinity, revision v0.1.0-beta.1
# Every command and its real output goes to this directory. No Ember service is
# started or enabled, no `ember init`, no scan and no model/network call is made.
set -u
cd "$(dirname "$0")" || exit 1
DEB=/tmp/opencode/ember-zip/Ember-by-Kituwa/site/releases/latest/ember_0.1.0~beta1_amd64.deb
SUMS=/tmp/opencode/ember-zip/Ember-by-Kituwa/site/releases/latest/SHA256SUMS
REV=v0.1.0-beta.1
TS=$(date -Is)

echo "revision: $REV" > 00-context.txt
echo "host: $(hostname)" >> 00-context.txt
echo "started: $TS" >> 00-context.txt
echo "deb: $DEB" >> 00-context.txt
{
  echo "--- pre-state $TS"
  dpkg -l ember 2>&1 | tail -2
  echo "passwd: $(getent passwd ember || echo absent)"
  ls -ld /etc/ember /var/lib/ember /var/log/ember 2>&1
  ls /lib/systemd/system/ember-*.service 2>&1
  echo "is-enabled: $(systemctl is-enabled ember-agent ember-broker 2>&1 | paste -sd, -)"
  echo "is-active:  $(systemctl is-active ember-agent ember-broker 2>&1 | paste -sd, -)"
} > 01-preflight.txt 2>&1

# 1. package hash before installing
{
  echo "--- $TS sha256 of package"
  sha256sum "$DEB"
  echo "--- expected line from SHA256SUMS"
  grep amd64.deb "$SUMS"
  echo "--- dpkg-deb control fields"
  dpkg-deb -f "$DEB" Package Version Architecture
} > 02-sha256.txt 2>&1

# 2. install (not apt: no repo fetch, the delivered .deb is the release)
{
  echo "--- $TS sudo dpkg -i"
  sudo dpkg -i "$DEB" 2>&1
  echo "DPKG_EXIT=$?"
} > 03-install.txt 2>&1
grep -q 'DPKG_EXIT=0' 03-install.txt && echo "INSTALL=PASS" >> 03-install.txt || echo "INSTALL=FAIL" >> 03-install.txt

# 3. the binary runs; status is the documented read-only command
{
  echo "--- $TS ember --version"
  ember --version 2>&1; echo "EXIT=$?"
  echo "--- ember --help"
  ember --help 2>&1; echo "EXIT=$?"
  echo "--- ember status (documented read-only, QUICKSTART step 2)"
  ember status 2>&1; echo "EXIT=$?"
} > 04-binary.txt 2>&1

# 3b. zero network: trace every socket syscall made by the three commands
{
  echo "--- $TS strace -f -e trace=network on version/help/status"
  strace -f -e trace=network -o net.trace ember --version >/dev/null 2>&1
  strace -f -e trace=network -o net2.trace ember --help >/dev/null 2>&1
  strace -f -e trace=network -o net3.trace ember status >/dev/null 2>&1
  cat net.trace net2.trace net3.trace
  echo "--- connect/sendto/socket lines:"
  grep -cE 'connect\(|sendto\(|sendmsg\(' net.trace net2.trace net3.trace
} > 05-network.txt 2>&1

# 3c. no key exists; init was never run
{
  echo "--- $TS key material"
  ls -la /etc/ember 2>&1
  echo "secrets.env: $(test -e /etc/ember/secrets.env && echo PRESENT || echo absent)"
  echo "DEEPSEEK env: $(env | grep -ci deepseek) matches"
} > 06-keys.txt 2>&1

# 4. units exist but are disabled and inactive
{
  echo "--- $TS unit files"
  ls -l /lib/systemd/system/ember-*.service
  echo "--- is-enabled"
  for u in ember-agent ember-broker; do
    printf '%s: ' "$u"; systemctl is-enabled "$u" 2>&1; echo "exit=$?"
  done
  echo "--- is-active"
  for u in ember-agent ember-broker; do
    printf '%s: ' "$u"; systemctl is-active "$u" 2>&1; echo "exit=$?"
  done
  echo "--- no process"
  pgrep -a ember || echo "no ember process"
  echo "--- unit state (first 12 lines each)"
  systemctl status ember-agent --no-pager -l 2>&1 | head -12
  systemctl status ember-broker --no-pager -l 2>&1 | head -12
} > 07-units.txt 2>&1

# 5. purge and prove clean removal
{
  echo "--- $TS sudo dpkg --purge ember"
  sudo dpkg --purge ember 2>&1
  echo "PURGE_EXIT=$?"
} > 08-purge.txt 2>&1
grep -q 'PURGE_EXIT=0' 08-purge.txt && echo "PURGE=PASS" >> 08-purge.txt || echo "PURGE=FAIL" >> 08-purge.txt

{
  echo "--- $TS post-purge state"
  echo "dpkg -l: $(dpkg -l ember 2>&1 | tail -1)"
  echo "binary: $(command -v ember || echo gone)"
  echo "unit files: $(ls /lib/systemd/system/ember-*.service 2>&1)"
  echo "is-enabled: $(systemctl is-enabled ember-agent ember-broker 2>&1 | paste -sd, -)"
  echo "is-active:  $(systemctl is-active ember-agent ember-broker 2>&1 | paste -sd, -)"
  echo "user: $(getent passwd ember || echo removed)"
  echo "group: $(getent group ember || echo removed)"
  for d in /etc/ember /var/lib/ember /var/log/ember /etc/systemd/system/ember-agent.service.d; do
    printf '%s: ' "$d"; if [ -e "$d" ]; then ls -ld "$d"; else echo gone; fi
  done
  echo "--- dpkg -L ember (must be empty)"
  dpkg -L ember 2>&1
  echo "--- files still mentioning ember under /etc/systemd, /usr/lib/systemd"
  find /etc/systemd /usr/lib/systemd /lib/systemd -maxdepth 3 -name '*ember*' 2>/dev/null
} > 09-post-purge.txt 2>&1

echo "finished: $(date -Is)" >> 00-context.txt
