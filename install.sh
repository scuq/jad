#!/bin/sh
# Install or upgrade jad from a GitHub release (ADR-007), on Linux, on WSL2,
# or on macOS (ADR-015).
#
#   curl -fsSL https://github.com/scuq/jad/releases/latest/download/install.sh | sh
#
# Arguments after "sh -s --" go to "jad install", for example
# "sh -s -- --image=never". Environment:
#   JAD_VERSION   a release tag such as v0.1.0; default the latest release
#   PREFIX           the binary goes to PREFIX/bin; default ~/.local
#   JAD_BASE_URL  download from this URL instead of GitHub
#   JAD_DESKTOP   0 installs no desktop app (ADR-018); default 1
# Run it again to upgrade.
set -eu

repo=scuq/jad
prefix=${PREFIX:-$HOME/.local}

die() {
	echo "jad install: $*" >&2
	exit 1
}

case $(uname -s) in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) die "jad runs on Linux and macOS only" ;;
esac
[ "$(id -u)" -ne 0 ] || die "run this as your normal user, not as root"

case $(uname -m) in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) die "no release binary for $(uname -m): build from source (docs/operator.md)" ;;
esac

if [ "$os" = darwin ]; then
	# macOS runs host repos only, through launchd (ADR-015).
	for c in launchctl security curl shasum ditto; do
		command -v "$c" >/dev/null 2>&1 || die "missing: $c"
	done
	sha256check() { shasum -a 256 -c "$@"; }
else
	# WSL2 runs the Linux binary. Without systemd, jad has no user services.
	if [ -n "${WSL_DISTRO_NAME:-}" ] && [ ! -d /run/systemd/system ]; then
		echo "jad install: systemd does not run in this WSL distribution" >&2
		echo "  add these lines to /etc/wsl.conf:" >&2
		echo "    [boot]" >&2
		echo "    systemd=true" >&2
		echo "  then run \"wsl.exe --shutdown\" in Windows, open the distribution again, and run this script again" >&2
		exit 1
	fi
	missing=
	for c in podman systemctl systemd-run loginctl curl sha256sum; do
		command -v "$c" >/dev/null 2>&1 || missing="$missing $c"
	done
	if [ -n "$missing" ]; then
		echo "jad install: missing:$missing" >&2
		echo "  Debian, Ubuntu: sudo apt install podman curl" >&2
		echo "  Fedora:         sudo dnf install podman curl" >&2
		echo "  Arch:           sudo pacman -S podman curl" >&2
		exit 1
	fi
	command -v certutil >/dev/null 2>&1 ||
		echo "note: without certutil (Debian, Ubuntu: libnss3-tools; Fedora: nss-tools; Arch: nss), trust the local CA in the browser yourself"
	sha256check() { sha256sum -c "$@"; }
fi

if [ -n "${JAD_BASE_URL:-}" ]; then
	base=$JAD_BASE_URL
elif [ -n "${JAD_VERSION:-}" ]; then
	base=https://github.com/$repo/releases/download/$JAD_VERSION
else
	base=https://github.com/$repo/releases/latest/download
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM
name=jad-$os-$arch
echo "downloading $base/$name"
curl -fsSL -o "$tmp/$name" "$base/$name"
curl -fsSL -o "$tmp/SHA256SUMS" "$base/SHA256SUMS"
grep "  $name\$" "$tmp/SHA256SUMS" >"$tmp/sum" || die "SHA256SUMS has no line for $name"
(cd "$tmp" && sha256check sum) || die "the checksum of $name does not match"

# A new file and a rename, so a running daemon keeps its old binary until
# the restart.
mkdir -p "$prefix/bin"
cp "$tmp/$name" "$prefix/bin/.jad.new"
chmod 0755 "$prefix/bin/.jad.new"
mv -f "$prefix/bin/.jad.new" "$prefix/bin/jad"
# aditor is the name of jad before ADR-012. jad install stops its service.
rm -f "$prefix/bin/aditor"
echo "installed $("$prefix/bin/jad" version)"

# The desktop app shows the web interface in a window (ADR-018). It goes to
# ~/Applications/jad.app on macOS, and to ~/.local/share/jad/desktop on
# Linux. WSL2 uses the browser of Windows.
desktop() {
	if [ "$os" = darwin ]; then
		app=jad-desktop-darwin-$arch.zip
	else
		app=jad-desktop-linux-$arch.tar.gz
	fi
	grep "  $app\$" "$tmp/SHA256SUMS" >"$tmp/appsum" || {
		echo "note: this release has no desktop app"
		return 0
	}
	echo "downloading $base/$app"
	curl -fsSL -o "$tmp/$app" "$base/$app"
	(cd "$tmp" && sha256check appsum) || die "the checksum of $app does not match"
	mkdir -p "$tmp/app"
	if [ "$os" = darwin ]; then
		ditto -x -k "$tmp/$app" "$tmp/app"
		dir=$HOME/Applications
		mkdir -p "$dir"
		rm -rf "$dir/jad.app"
		mv "$tmp/app/jad.app" "$dir/jad.app"
		# The app is not notarized. A download through curl has no
		# quarantine flag, so this only clears a flag of an earlier copy.
		xattr -dr com.apple.quarantine "$dir/jad.app" 2>/dev/null || true
		echo "installed $dir/jad.app"
	else
		tar -xzf "$tmp/$app" -C "$tmp/app"
		dir=${XDG_DATA_HOME:-$HOME/.local/share}/jad/desktop
		mkdir -p "$(dirname "$dir")"
		rm -rf "$dir"
		mv "$tmp/app" "$dir"
		echo "installed $dir"
	fi
}
if [ "${JAD_DESKTOP:-1}" != 0 ] && [ -z "${WSL_DISTRO_NAME:-}" ]; then
	desktop
fi

case ":$PATH:" in
*":$prefix/bin:"*) ;;
*) echo "note: $prefix/bin is not on PATH; add it in your shell profile" ;;
esac

# Linux: the unit, the menu entry, linger, the image, the start, and the
# checks. macOS: the launch agent, the keychain trust, the start, and the
# checks.
exec "$prefix/bin/jad" install --now "$@"
