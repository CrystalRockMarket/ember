# Rollback reference — Ember 0.1.0-beta.2

Release changes: site tree, four new packages, nginx header snippet, vhost
header inheritance fix on kituwa-cloud-1. The previous vhost was backed up
before the change.

## 1. nginx (header snippet + vhost)

Host backup: `/etc/nginx/sites-available/ember.kituwa.com.conf.bak-20261128T212044Z`

```sh
ssh kituwa-cloud-1 'sudo cp -a /etc/nginx/sites-available/ember.kituwa.com.conf.bak-20261128T212044Z \
  /etc/nginx/sites-available/ember.kituwa.com.conf && sudo nginx -t && sudo systemctl reload nginx'
```

The snippet at `/etc/nginx/snippets/ember-headers.conf` may stay; the restored
vhost does not include it. Remove it only if no other vhost uses it.

## 2. Site / downloads back to beta.1

The immutable beta.1 release folder is still present at
`/var/www/ember.kituwa.com/releases/0.1.0-beta.1/` and in the repo. Replace
`latest/` with those four packages and checksums:

```sh
ssh kituwa-cloud-1 'sudo sh -c "rm -f /var/www/ember.kituwa.com/releases/latest/*;
  cp /var/www/ember.kituwa.com/releases/0.1.0-beta.1/* /var/www/ember.kituwa.com/releases/latest/;
  chown -R ubuntu:ubuntu /var/www/ember.kituwa.com/releases/latest"'
```

To roll back the marketing/docs copy as well, check out the beta.1 site files
from commit `c3bd2ba` (or the beta.1 tag) and run `./deploy/publish.sh`.

## 3. Package on a server

Downgrading is possible but **not recommended**: beta.1 has S1 and S2.

```sh
sudo apt install ./ember_0.1.0~beta1_amd64.deb   # emergency only
```

Prefer to purge and stay uninstalled until a fixed build is available:

```sh
sudo apt purge ember   # audit log in /var/log/ember is kept on purpose
```

## 4. Private status page

`deploy/private/index.html` is generated from `site/releases/latest/SHA256SUMS`.
After restoring beta.1, regenerate it with the beta.1 checksums or restore the
previous private page from the lead's backup. It is gated and only reports
release state.

## Verification after rollback

```sh
curl -fsSL https://ember.kituwa.com/releases/latest/SHA256SUMS
curl -sSI https://ember.kituwa.com/install.sh | grep -i content-type
ssh kituwa-cloud-1 'sudo nginx -t'
```
