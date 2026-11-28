# Ember by Kituwa, v0.1.0-beta.1

## What's in this zip

| Folder | What it is |
|---|---|
| `ember/` | The source repo, ready to push to `github.com/CrystalRockMarket/ember` (Go, MIT, zero dependencies) |
| `site/` | ember.kituwa.com, a complete static site. Upload it as-is (see `DEPLOY.md`) |
| `site/releases/latest/` | Ready-to-install `.deb` packages (amd64 + arm64), tarballs and `SHA256SUMS` |
| `DEPLOY.md` | Caddy/nginx config and how to publish new releases |

## Test it today (on your VM)

```sh
# snapshot the VM first
scp site/releases/latest/ember_0.1.0~beta1_amd64.deb you@vm:
ssh you@vm
sudo apt install ./ember_0.1.0~beta1_amd64.deb
sudo ember init          # DeepSeek key, power (start with observe), your SMTP server, locks
sudo ember scan
sudo ember chat
```

Then follow `ember/docs/QUICKSTART.md` (also on the site's docs page). It has scenarios that trigger each detector on purpose.

When your Linux docs are ready:

```sh
sudo ember docs ingest /srv/ember-docs /usr/share/man
```

The guide is `ember/docs/RAG-GUIDE.md`.

## Pushing to GitHub

```sh
cd ember
git init && git add . && git commit -m "Ember 0.1.0-beta.1"
git branch -M main
git remote add origin git@github.com:CrystalRockMarket/ember.git
git push -u origin main
git tag v0.1.0-beta.1 && git push --tags
```
