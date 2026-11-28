# Getting Ember into apt

The path from "a .deb on our website" to "`apt install ember` on every Ubuntu" has four stages. Each one builds trust for the next.

## Stage 1: our own downloads (now)

`scripts/build-release.sh` produces `ember_<ver>_{amd64,arm64}.deb`, tarballs and `SHA256SUMS`. Host them at `https://ember.kituwa.com/releases/<version>/` and point `releases/latest/` at the newest. `install.sh` downloads the right `.deb`, verifies its checksum and installs it with apt.

## Stage 2: our own apt repository

This gives users `apt update && apt upgrade` for Ember:

1. Create a signing key: `gpg --quick-gen-key "Kituwa Ember Archive <ember@kituwa.com>" rsa4096 sign 3y`
2. Build a repository with `reprepro` (or `aptly`) under `https://ember.kituwa.com/apt/`.
3. Publish the public key at `https://ember.kituwa.com/apt/ember-archive-keyring.gpg`.
4. Users add it the modern way, with the key scoped to this repo only:
   ```sh
   sudo install -d /etc/apt/keyrings
   curl -fsSL https://ember.kituwa.com/apt/ember-archive-keyring.gpg | sudo tee /etc/apt/keyrings/ember.gpg >/dev/null
   echo "deb [signed-by=/etc/apt/keyrings/ember.gpg] https://ember.kituwa.com/apt stable main" | sudo tee /etc/apt/sources.list.d/ember.list
   sudo apt update && sudo apt install ember
   ```

## Stage 3: a Launchpad PPA

`ppa:kituwa/ember`. Launchpad builds from **source packages**, which is good practice for Stage 4. The `packaging/debian-source/debian/` directory is a starting point using `dh-golang`:

```sh
cp -r packaging/debian-source/debian .
dch -v 0.1.0~beta1-1~ppa1 --distribution noble "PPA build"
debuild -S -sa
dput ppa:kituwa/ember ../ember_0.1.0~beta1-1~ppa1_source.changes
```

## Stage 4: Debian, then Ubuntu

Ubuntu automatically syncs most packages from Debian, so the route to "in Ubuntu" usually runs **through Debian**:

1. File an **ITP** (Intent To Package) bug against `wnpp` in the Debian BTS.
2. Find a **sponsor** (a Debian Developer). The Debian Go Packaging Team is the natural home: Ember has **zero Go dependencies**, which removes the usual biggest hurdle (packaging every dependency first).
3. Upload to `unstable`. After it migrates to `testing`, Ubuntu picks it up in its next development release's automatic sync.
4. Other distributions: Fedora/EPEL (an RPM spec is a short step from the tarball), Arch (AUR `PKGBUILD`), NixOS.

What reviewers will look for, all of which Ember is set up for:

- A DFSG-free licence (MIT) ✓
- Builds from source with no network access ✓
- No bundled third-party code ✓
- Lintian-clean packaging (run `lintian` on the built package, fix the warnings)
- A man page: generate `ember.1` from `ember help` (e.g. with `help2man`) before Stage 3
- Sensible behaviour on install. Ember installs **inactive** and starts nothing until `ember init` ✓
