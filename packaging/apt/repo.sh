#!/bin/sh
# repo.sh makes the signed apt repository of jad from Debian packages
# (ADR-020). The GnuPG home in GNUPGHOME must hold the signing key.
#
# usage: repo.sh SITE KEYID DEB...
#   SITE   the directory of the site; repo.sh writes dists/, pool/, and jad.asc
#   KEYID  the fingerprint of the signing key
set -eu

[ $# -ge 3 ] || { echo "usage: repo.sh SITE KEYID DEB..." >&2; exit 2; }
site=$1 key=$2
shift 2
pool=pool/main/j/jad
mkdir -p "$site/$pool"
for deb in "$@"; do
	cp "$deb" "$site/$pool/"
done
cd "$site"
for arch in amd64 arm64; do
	dir=dists/stable/main/binary-$arch
	mkdir -p "$dir"
	apt-ftparchive --arch "$arch" packages pool >"$dir/Packages"
	gzip -9nkf "$dir/Packages"
done
apt-ftparchive \
	-o APT::FTPArchive::Release::Origin=jad \
	-o APT::FTPArchive::Release::Label=jad \
	-o APT::FTPArchive::Release::Suite=stable \
	-o APT::FTPArchive::Release::Codename=stable \
	-o APT::FTPArchive::Release::Architectures="amd64 arm64" \
	-o APT::FTPArchive::Release::Components=main \
	release dists/stable >dists/stable/Release
gpg --batch --yes --local-user "$key" --clearsign -o dists/stable/InRelease dists/stable/Release
gpg --batch --yes --local-user "$key" --armor --detach-sign -o dists/stable/Release.gpg dists/stable/Release
gpg --batch --yes --armor --export "$key" >jad.asc
