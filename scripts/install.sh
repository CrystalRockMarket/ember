#!/bin/sh
# Ember by Kituwa — installer for Ubuntu Server (beta)
#   curl -fsSL https://ember.kituwa.com/install.sh | sudo sh
# Prefer to read before you run? Good instinct:
#   curl -fsSLO https://ember.kituwa.com/install.sh && less install.sh && sudo sh install.sh
#
# What this does: downloads the .deb for your CPU from ember.kituwa.com,
# checks its SHA-256 against the published SHA256SUMS, and installs it with
# apt. It does not start Ember — you run `sudo ember init` yourself.
set -eu

BASE="${EMBER_BASE:-https://ember.kituwa.com/releases}"
REL="${EMBER_VERSION:-latest}"

say()  { printf '\033[38;2;250;128;91m›\033[0m %s\n' "$*"; }
fail() { printf '\033[38;2;255;107;91m✗\033[0m %s\n' "$*" >&2; exit 1; }

[ "$(id -u)" -eq 0 ] || fail "Run as root:  curl -fsSL https://ember.kituwa.com/install.sh | sudo sh"
command -v systemctl >/dev/null 2>&1 || fail "Ember needs systemd."
command -v apt-get   >/dev/null 2>&1 || fail "Ember packages are .deb (Ubuntu/Debian)."
OS_ID="$(. /etc/os-release 2>/dev/null && echo "${ID:-}")"
OS_NAME="$(. /etc/os-release 2>/dev/null && echo "${PRETTY_NAME:-unknown}")"
[ "$OS_ID" = "ubuntu" ] || say "This is $OS_NAME. Ember targets Ubuntu Server 22.04/24.04; continuing anyway."

case "$(dpkg --print-architecture)" in
  amd64) ARCH=amd64 ;;
  arm64) ARCH=arm64 ;;
  *) fail "Unsupported architecture $(dpkg --print-architecture) (amd64 and arm64 only)." ;;
esac

TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
fetch() { if command -v curl >/dev/null 2>&1; then curl -fsSL "$1" -o "$2"; else wget -qO "$2" "$1"; fi; }

say "Fetching release list"
fetch "$BASE/$REL/SHA256SUMS" "$TMP/SHA256SUMS" || fail "Could not download $BASE/$REL/SHA256SUMS"
DEB="$(grep -o "ember_[^ ]*_${ARCH}\.deb" "$TMP/SHA256SUMS" | head -n1)"
[ -n "$DEB" ] || fail "No $ARCH package in this release."

say "Downloading $DEB"
fetch "$BASE/$REL/$DEB" "$TMP/$DEB" || fail "Download failed."
say "Verifying checksum"
( cd "$TMP" && grep " $DEB\$" SHA256SUMS | sha256sum -c --quiet - ) || fail "Checksum mismatch — not installing."

say "Installing"
DEBIAN_FRONTEND=noninteractive apt-get install -y -q "$TMP/$DEB" >/dev/null

printf '\n  \033[1mEmber is installed.\033[0m  Next:  \033[38;2;250;128;91msudo ember init\033[0m\n'
printf '  Beta software. Hope for the best, prepare for the worst: keep tested backups.\n\n'
