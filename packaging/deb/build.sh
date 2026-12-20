#!/bin/sh
# build.sh makes the Debian package of jad from a release binary (ADR-020).
#
# usage: build.sh VERSION ARCH BINARY OUTDIR
#   VERSION  the release without "v", for example 0.3.0
#   ARCH     amd64 or arm64
#   BINARY   the binary jad-linux-ARCH of the release
#   OUTDIR   the directory for jad_VERSION_ARCH.deb
set -eu

[ $# -eq 4 ] || { echo "usage: build.sh VERSION ARCH BINARY OUTDIR" >&2; exit 2; }
version=$1 arch=$2 bin=$3 out=$4
case $version in
[0-9]*.[0-9]*.[0-9]*) ;;
*) echo "build.sh: $version is not a version such as 0.3.0" >&2; exit 2 ;;
esac
case $arch in
amd64 | arm64) ;;
*) echo "build.sh: the architecture must be amd64 or arm64" >&2; exit 2 ;;
esac

root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
install -d -m 0755 "$root/DEBIAN" "$root/usr/bin" "$root/usr/share/doc/jad"
install -m 0755 "$bin" "$root/usr/bin/jad"
cat >"$root/usr/share/doc/jad/copyright" <<COPY
Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/
Upstream-Name: jad
Source: https://github.com/scuq/jad
COPY
size=$(du -sk "$root/usr" | cut -f1)
cat >"$root/DEBIAN/control" <<CONTROL
Package: jad
Version: $version
Architecture: $arch
Maintainer: jad <noreply@github.com>
Installed-Size: $size
Depends: libc6 (>= 2.31), libpam0g
Recommends: podman, uidmap, libnss3-tools
Section: devel
Priority: optional
Homepage: https://github.com/scuq/jad
Description: isolated containers for AI agents, one per repo
 jad runs Claude Code, Codex, and a shell in one rootless podman
 container per repo. Each user runs 'jad install --now' after the
 installation. 'sudo jad gateway install' adds the network gateway.
CONTROL
mkdir -p "$out"
dpkg-deb --root-owner-group -Zxz --build "$root" "$out/jad_${version}_${arch}.deb" >/dev/null
echo "$out/jad_${version}_${arch}.deb"
