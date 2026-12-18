#!/bin/sh
# Install or upgrade aditor from a GitHub release (ADR-007).
#
#   curl -fsSL https://github.com/scuq/aditor/releases/latest/download/install.sh | sh
#
# Arguments after "sh -s --" go to "aditor install", for example
# "sh -s -- --image=never". Environment:
#   ADITOR_VERSION   a release tag such as v0.1.0; default the latest release
#   PREFIX           the binary goes to PREFIX/bin; default ~/.local
#   ADITOR_BASE_URL  download from this URL instead of GitHub
# Run it again to upgrade.
set -eu

repo=scuq/aditor
prefix=${PREFIX:-$HOME/.local}

die() {
	echo "aditor install: $*" >&2
	exit 1
}

[ "$(uname -s)" = Linux ] || die "aditor runs on Linux only"
[ "$(id -u)" -ne 0 ] || die "run this as your normal user, not as root: aditor uses rootless podman"

case $(uname -m) in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) die "no release binary for $(uname -m): build from source (docs/operator.md)" ;;
esac

missing=
for c in podman systemctl systemd-run loginctl curl sha256sum; do
	command -v "$c" >/dev/null 2>&1 || missing="$missing $c"
done
if [ -n "$missing" ]; then
	echo "aditor install: missing:$missing" >&2
	echo "  Debian, Ubuntu: sudo apt install podman curl" >&2
	echo "  Fedora:         sudo dnf install podman curl" >&2
	echo "  Arch:           sudo pacman -S podman curl" >&2
	exit 1
fi

if [ -n "${ADITOR_BASE_URL:-}" ]; then
	base=$ADITOR_BASE_URL
elif [ -n "${ADITOR_VERSION:-}" ]; then
	base=https://github.com/$repo/releases/download/$ADITOR_VERSION
else
	base=https://github.com/$repo/releases/latest/download
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM
name=aditor-linux-$arch
echo "downloading $base/$name"
curl -fsSL -o "$tmp/$name" "$base/$name"
curl -fsSL -o "$tmp/SHA256SUMS" "$base/SHA256SUMS"
grep "  $name\$" "$tmp/SHA256SUMS" >"$tmp/sum" || die "SHA256SUMS has no line for $name"
(cd "$tmp" && sha256sum -c sum) || die "the checksum of $name does not match"

# A new file and a rename, so a running daemon keeps its old binary until
# the restart.
mkdir -p "$prefix/bin"
cp "$tmp/$name" "$prefix/bin/.aditor.new"
chmod 0755 "$prefix/bin/.aditor.new"
mv -f "$prefix/bin/.aditor.new" "$prefix/bin/aditor"
echo "installed $("$prefix/bin/aditor" version)"

case ":$PATH:" in
*":$prefix/bin:"*) ;;
*) echo "note: $prefix/bin is not on PATH; add it in your shell profile" ;;
esac

# The unit, the menu entry, linger, the image, the start, and the checks.
exec "$prefix/bin/aditor" install --now "$@"
