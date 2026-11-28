#!/usr/bin/env bash
# Publish the Ember site to kituwa-cloud-1.
#
# Worker (trinity) builds and pushes; the Google host only serves. This script
# copies a finished static tree — it never starts a build on the host.
#
#   ./deploy/publish.sh            # publish + live checks
#   ./deploy/publish.sh --dry-run  # show what would change
#
# The private status page goes to /var/www/ember.kituwa.com-private, which only
# the gated /admin/ location maps to; it is never inside the public root.
set -euo pipefail

HOST="${HOST:-kituwa-cloud-1}"
PUBLIC_ROOT="/var/www/ember.kituwa.com"
PRIVATE_ROOT="/var/www/ember.kituwa.com-private"
SRC="$(cd "$(dirname "$0")/.." && pwd)"
SITE="$SRC/site"
PRIVATE="$SRC/deploy/private"
DRY=""
[ "${1:-}" = "--dry-run" ] && DRY="--dry-run"

[ -d "$SITE" ] || { echo "missing $SITE" >&2; exit 1; }

echo "==> publishing $SITE to $HOST:$PUBLIC_ROOT"

ssh "$HOST" "sudo -n mkdir -p $PUBLIC_ROOT $PRIVATE_ROOT && sudo -n chown -R ubuntu:ubuntu $PUBLIC_ROOT $PRIVATE_ROOT && sudo -n chmod -R a+rX $PUBLIC_ROOT $PRIVATE_ROOT"

# Public tree: exactly what a browser may fetch. No repo metadata, no deploy
# files, no private page.
rsync -az --delete --no-group --rsync-path="sudo -n rsync" --chown=ubuntu:ubuntu $DRY \
  --exclude '.git' \
  --exclude '.gitignore' \
  --exclude 'deploy' \
  --exclude '*.bak-*' \
  --chmod=D755,F644 \
  "$SITE/" "$HOST:$PUBLIC_ROOT/"

# Private status page: its own root, gated by auth_request on the host.
if [ -n "$(ls -A "$PRIVATE" 2>/dev/null || true)" ]; then
  rsync -az --delete --no-group --rsync-path="sudo -n rsync" --chown=ubuntu:ubuntu $DRY \
    --chmod=D755,F644 "$PRIVATE/" "$HOST:$PRIVATE_ROOT/"
fi

if [ -z "$DRY" ]; then
  echo "==> checking the live responses"
  ssh "$HOST" "sudo -n nginx -t"
  curl -sS -o /dev/null -w 'index           %{http_code}\n' https://ember.kituwa.com/
  curl -sS -o /dev/null -w 'docs            %{http_code}\n' https://ember.kituwa.com/docs/
  curl -sS -o /dev/null -w 'install.sh      %{http_code}\n' https://ember.kituwa.com/install.sh
  curl -sS -o /dev/null -w 'unknown path    %{http_code}\n' https://ember.kituwa.com/this-path-does-not-exist
  curl -sS -o /dev/null -w 'admin (302)     %{http_code}\n' https://ember.kituwa.com/admin/
fi
