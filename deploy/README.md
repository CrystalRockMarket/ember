# Deploying ember.kituwa.com

The `site/` folder is a complete static site. Copy it to your server, e.g. `/var/www/ember.kituwa.com/`.

## Caddy

```
ember.kituwa.com {
    root * /var/www/ember.kituwa.com
    encode zstd gzip
    file_server
    handle_errors {
        rewrite * /404.html
        file_server
    }
    @sh path /install.sh
    header @sh Content-Type "text/plain; charset=utf-8"
    @rel path /releases/*
    header @rel Cache-Control "no-cache"
}
```

## nginx

Security headers live in `deploy/nginx-ember-headers.conf` and must be
installed as `/etc/nginx/snippets/ember-headers.conf`. nginx does not merge
`add_header` across levels: every location that declares a header includes
the snippet, otherwise it silently loses HSTS, CSP, nosniff and
X-Frame-Options.

```
server {
    server_name ember.kituwa.com;
    root /var/www/ember.kituwa.com;
    index index.html;
    error_page 404 /404.html;
    include /etc/nginx/snippets/ember-headers.conf;
    location = /install.sh {
        default_type text/plain;
        include /etc/nginx/snippets/ember-headers.conf;
        add_header Cache-Control "no-cache";
    }
    location /releases/ {
        autoindex off;
        include /etc/nginx/snippets/ember-headers.conf;
        add_header Cache-Control "no-cache";
    }
    location ~* \.(webp|png|jpg|svg|ico|css|js)$ { expires 7d; }
    # listen 443 ssl; … (certbot --nginx -d ember.kituwa.com)
}
```

Add a DNS record for `ember` pointing at your server, then issue a certificate. Caddy does this automatically; for nginx, use certbot.

## Publishing a new release

1. In the repo: `VERSION=0.1.1-beta.1 ./scripts/build-release.sh`
2. Copy `dist/*.deb dist/*.tar.gz` and the `SHA256SUMS` lines for them into `site/releases/<version>/`.
3. Replace the contents of `site/releases/latest/` with the new version (install.sh always reads `latest/SHA256SUMS`).
4. Update `docs/AUDIT.md` with that release's audit entry.

The site's docs page is generated from the repo's markdown docs (`docs/*.md` and `SECURITY.md`). Keep them in sync when you change behaviour.
