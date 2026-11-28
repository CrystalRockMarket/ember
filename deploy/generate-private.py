#!/usr/bin/env python3
"""Generate the private /admin/ status page for ember.kituwa.com.

The page is static and lives in deploy/private/index.html. It is published to
/var/www/ember.kituwa.com-private (a root outside the public document root) and
served only through nginx auth_request -> oauth2-proxy (Pocket ID).

Inputs, all local:
  site/releases/latest/SHA256SUMS        package names + digests
  deploy/receipts/live-checks.json       {"check": {"status": ..., "evidence": ...}}
  deploy/receipts/served-checksums.txt   digest comparison of served bytes (optional)

Usage: ./deploy/generate-private.py [--publish-time "2026-11-28T16:20:00Z"]
"""
from __future__ import annotations

import html
import json
import pathlib
import sys
from datetime import datetime, timezone

ROOT = pathlib.Path(__file__).resolve().parent.parent
SUMS = ROOT / "site/releases/latest/SHA256SUMS"
CHECKS = ROOT / "deploy/receipts/live-checks.json"
SERVED = ROOT / "deploy/receipts/served-checksums.txt"
OUT = ROOT / "deploy/private/index.html"
RELEASE = "v0.1.0-beta.2"

SSO_STAGES = [
    ("discovery", "https://auth.kituwa.com/.well-known/openid-configuration", "verified at publish"),
    ("authorize", "GET /admin/ -> 302 to auth.kituwa.com", "verified at publish"),
    ("callback", "registered exact URI /admin/oidc/callback", "verified at publish"),
    ("token", "oauth2-proxy code exchange", "exercised only by a real sign-in"),
    ("userinfo", "oauth2-proxy id_token claims incl. groups", "exercised only by a real sign-in"),
    ("session", "operator passkey ceremony, cookie _kituwa_ember", "PENDING operator sign-in"),
]


def esc(s: object) -> str:
    return html.escape(str(s), quote=True)


def read_sums() -> list[tuple[str, str]]:
    rows = []
    for line in SUMS.read_text().splitlines():
        line = line.strip()
        if not line:
            continue
        digest, name = line.split(None, 1)
        rows.append((name.strip(), digest))
    return rows


def read_checks() -> dict:
    if CHECKS.exists():
        return json.loads(CHECKS.read_text())
    return {}


def read_served() -> dict[str, str]:
    out: dict[str, str] = {}
    if SERVED.exists():
        for line in SERVED.read_text().splitlines():
            parts = line.split()
            if len(parts) >= 2:
                out[parts[-1]] = parts[0]
    return out


def badge(ok: bool) -> str:
    return '<span class="ok">PASS</span>' if ok else '<span class="bad">FAIL</span>'


def main() -> int:
    publish_time = None
    if "--publish-time" in sys.argv:
        publish_time = sys.argv[sys.argv.index("--publish-time") + 1]
    publish_time = publish_time or datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")

    packages = read_sums()
    checks = read_checks()
    served = read_served()

    pkg_rows = []
    for name, digest in packages:
        match = served.get(name)
        verified = "match" if match == digest else ("mismatch" if match else "not checked")
        pkg_rows.append(
            f"<tr><td><code>{esc(name)}</code></td>"
            f"<td><code class=t>{esc(digest)}</code></td>"
            f"<td class={'ok' if verified == 'match' else 'muted'}>{esc(verified)}</td></tr>"
        )

    check_rows = []
    for name, c in checks.items():
        ok = str(c.get("status", "")).lower() in {"pass", "ok", "true", "yes"}
        check_rows.append(
            f"<tr><td>{esc(name)}</td><td>{badge(ok)}</td>"
            f"<td><code>{esc(c.get('evidence', ''))}</code></td></tr>"
        )
    if not check_rows:
        check_rows.append('<tr><td colspan=3 class="muted">checks have not been recorded yet</td></tr>')

    sso_rows = []
    for stage, what, state in SSO_STAGES:
        cls = "bad" if state.startswith("PENDING") else "ok"
        sso_rows.append(
            f"<tr><td><code>{esc(stage)}</code></td><td>{esc(what)}</td>"
            f"<td class={cls}>{esc(state)}</td></tr>"
        )

    doc = f"""<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<title>Ember status · private</title>
<style>
:root {{ --bg:#171817; --panel:#20211f; --line:#35352f; --ink:#f4ebe0; --muted:#c3b8ac;
        --ember:#fa805b; --ok:#8fb996; --bad:#ff6b5b; }}
* {{ box-sizing:border-box; }}
body {{ margin:0; background:var(--bg); color:var(--ink);
        font:16px/1.6 system-ui,-apple-system,"Segoe UI",Roboto,Ubuntu,sans-serif; }}
main {{ width:min(1040px,calc(100% - 40px)); margin:0 auto; padding:40px 0 72px; }}
h1 {{ font-size:1.6rem; margin:0 0 4px; letter-spacing:-.02em; }}
h2 {{ font-size:.78rem; font-family:ui-monospace,"SFMono-Regular",Consolas,monospace;
      letter-spacing:.18em; text-transform:uppercase; color:var(--ember);
      margin:38px 0 12px; }}
p.sub {{ color:var(--muted); margin:0 0 8px; }}
.pill {{ display:inline-block; border:1px solid var(--line); border-radius:999px;
         padding:2px 10px; font-size:.75rem; color:var(--muted); }}
table {{ width:100%; border-collapse:collapse; background:var(--panel);
         border:1px solid var(--line); border-radius:10px; overflow:hidden; }}
th,td {{ text-align:left; padding:9px 12px; border-bottom:1px solid var(--line);
         vertical-align:top; font-size:.9rem; }}
th {{ color:var(--muted); font-weight:600; font-size:.74rem; text-transform:uppercase;
      letter-spacing:.1em; }}
tr:last-child td {{ border-bottom:none; }}
code {{ font-family:ui-monospace,"SFMono-Regular",Consolas,monospace; font-size:.82rem;
        color:var(--muted); word-break:break-all; }}
code.t {{ color:var(--ink); }}
.ok {{ color:var(--ok); font-weight:650; }}
.bad {{ color:var(--bad); font-weight:650; }}
.muted {{ color:#8d857c; }}
a {{ color:#ffc29d; }}
.note {{ margin-top:10px; color:var(--muted); font-size:.86rem; }}
</style>
</head>
<body>
<main>
  <span class="pill">private · operators only</span>
  <h1>Ember by Kituwa — release status</h1>
  <p class="sub">Release <strong>{esc(RELEASE)}</strong> · public beta · published <code>{esc(publish_time)}</code></p>
  <p class="sub">Public site: <a href="https://ember.kituwa.com/">ember.kituwa.com</a></p>

  <h2>Packages and digests</h2>
  <table>
    <tr><th>Package</th><th>SHA-256 (published)</th><th>Served bytes</th></tr>
    {''.join(pkg_rows)}
  </table>
  <p class="note">Digests are read from the published <code>/releases/latest/SHA256SUMS</code>;
  the last column is the digest of the file fetched over HTTPS from this host.</p>

  <h2>Live checks</h2>
  <table>
    <tr><th>Check</th><th>Result</th><th>Evidence</th></tr>
    {''.join(check_rows)}
  </table>

  <h2>Pocket ID gate</h2>
  <table>
    <tr><th>Stage</th><th>What it proves</th><th>State</th></tr>
    {''.join(sso_rows)}
  </table>
  <p class="note">The final stage needs the owner's passkey. Until it is recorded, the gate is
  wired and redirecting but the sign-in journey is unverified.</p>

  <h2>Operations</h2>
  <ul class="note">
    <li>Gate: oauth2-proxy v7.12.0, 127.0.0.1:4193, client <code>Ember — Admin</code>, group <code>operators</code>.</li>
    <li>Public root <code>/var/www/ember.kituwa.com</code>; this page lives in <code>/var/www/ember.kituwa.com-private</code>.</li>
    <li>Publish and rollback: <code>deploy/publish.sh</code>, <code>deploy/rollback.sh</code> in the project.</li>
  </ul>
</main>
</body>
</html>
"""
    OUT.parent.mkdir(parents=True, exist_ok=True)
    OUT.write_text(doc)
    print(f"wrote {OUT} ({len(doc)} bytes)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
