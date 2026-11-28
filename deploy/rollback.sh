#!/usr/bin/env bash
# Roll back the ember.kituwa.com release on kituwa-cloud-1.
#
# Reverses exactly what this release added:
#   1. disables the vhost and reloads nginx (the origin had no vhost before),
#   2. stops and removes the Pocket ID gate container for /admin/,
#   3. leaves the two /var/www roots and the certificate in place so a
#      re-publish or certbot renewal needs no DNS or ACME wait. Remove them
#      with `--purge-roots` if the surface is being retired for good.
#
#   ./deploy/rollback.sh                # stop serving, keep files
#   ./deploy/rollback.sh --purge-roots  # also delete the published trees
#
# The Pocket ID client "Ember — Admin" is not deleted automatically; revoke it
# in auth.kituwa.com if the surface is retired (it grants nothing until nginx
# and the gate are running).
set -euo pipefail
HOST="${HOST:-kituwa-cloud-1}"
PUBLIC_ROOT="/var/www/ember.kituwa.com"
PRIVATE_ROOT="/var/www/ember.kituwa.com-private"
PURGE=""
[ "${1:-}" = "--purge-roots" ] && PURGE=1

ssh "$HOST" "sudo -n rm -f /etc/nginx/sites-enabled/ember.kituwa.com.conf \
  && sudo -n nginx -t && sudo -n systemctl reload nginx \
  && (sudo -n docker compose -f /home/ubuntu/services/ember-gate/docker-compose.yml down || true)"
echo "==> vhost disabled, gate stopped"

if [ -n "$PURGE" ]; then
  ssh "$HOST" "sudo -n rm -rf $PUBLIC_ROOT $PRIVATE_ROOT"
  echo "==> roots removed"
fi

curl -sS -o /dev/null -w 'https now: %{http_code}\n' https://ember.kituwa.com/ || true
