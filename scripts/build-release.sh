#!/usr/bin/env bash
# Build Ember release artifacts: static binaries, .deb packages, tarballs
# and SHA256SUMS, into ./dist. Needs Go 1.22+ and dpkg-deb.
set -euo pipefail
cd "$(dirname "$0")/.."
VERSION="${VERSION:-0.1.0-beta.1}"
DEBVER="$(echo "$VERSION" | sed 's/-beta\./~beta/; s/-rc\./~rc/')"
OUT=dist
rm -rf "$OUT" && mkdir -p "$OUT"
go test ./...
for ARCH in amd64 arm64; do
  echo "› building $ARCH"
  BIN="$OUT/ember-linux-$ARCH"
  CGO_ENABLED=0 GOOS=linux GOARCH=$ARCH go build -trimpath \
    -ldflags "-s -w -X github.com/CrystalRockMarket/ember/internal/paths.Version=$VERSION" \
    -o "$BIN" ./cmd/ember

  # tarball
  T="$OUT/ember_${VERSION}_linux_${ARCH}"
  mkdir -p "$T"
  cp "$BIN" "$T/ember"; cp packaging/systemd/*.service README.md LICENSE SECURITY.md "$T/"
  tar -C "$OUT" -czf "$T.tar.gz" "$(basename "$T")"; rm -rf "$T"

  # .deb
  R="$OUT/deb-$ARCH"
  install -d "$R/DEBIAN" "$R/usr/bin" "$R/lib/systemd/system" "$R/usr/share/doc/ember" "$R/etc/ember"
  install -m 0755 "$BIN" "$R/usr/bin/ember"
  install -m 0644 packaging/systemd/ember-agent.service packaging/systemd/ember-broker.service "$R/lib/systemd/system/"
  install -m 0644 README.md SECURITY.md docs/*.md "$R/usr/share/doc/ember/"
  install -m 0644 LICENSE "$R/usr/share/doc/ember/copyright"
  install -m 0755 packaging/debian/DEBIAN/postinst packaging/debian/DEBIAN/prerm packaging/debian/DEBIAN/postrm "$R/DEBIAN/"
  SIZE=$(du -sk "$R" | cut -f1)
  cat > "$R/DEBIAN/control" <<CTL
Package: ember
Version: $DEBVER
Section: admin
Priority: optional
Architecture: $ARCH
Maintainer: Kituwa <ember@kituwa.com>
Installed-Size: $SIZE
Depends: systemd, adduser, util-linux
Recommends: unattended-upgrades
Suggests: ollama, gocryptfs, cryptsetup
Homepage: https://ember.kituwa.com
Description: AI systems administrator for Ubuntu Server (beta)
 Ember watches an Ubuntu server, explains what it sees, fixes what its
 configured power level allows, emails alerts and a nightly report, and
 keeps a tamper-evident audit log of every action. It uses DeepSeek (or a
 local Ollama model) grounded on a local documentation library.
 .
 Privileged work goes through a small root broker that enforces policy
 and runs commands in a systemd sandbox; paths you lock are hidden by the
 kernel. Beta software: keep tested backups.
CTL
  dpkg-deb --root-owner-group --build "$R" "$OUT/ember_${DEBVER}_${ARCH}.deb" >/dev/null
  rm -rf "$R"
done
(cd "$OUT" && sha256sum *.deb *.tar.gz ember-linux-* > SHA256SUMS)
echo "✓ artifacts in $OUT/"; ls -la "$OUT"
