#!/bin/sh
# Print the section of one version from CHANGELOG.md (ADR-008).
#
#   .github/changelog.sh v0.1.0 [CHANGELOG.md]
#
# Fails for a version that is not semver, and for a missing or empty section.
set -eu

[ $# -ge 1 ] || { echo "usage: $0 vX.Y.Z [FILE]" >&2; exit 2; }
tag=$1
file=${2:-CHANGELOG.md}

# Semantic Versioning 2.0.0, with a v in front; no build metadata.
semver='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$'
if ! printf '%s\n' "$tag" | grep -Eq "$semver"; then
	echo "$tag is not a semver tag such as v1.2.3 or v1.2.3-rc.1" >&2
	exit 1
fi
version=${tag#v}

# The lines after "## [VERSION]" up to the next "## " heading or the links.
notes=$(awk -v v="$version" '
	index($0, "## [" v "]") == 1 { on = 1; next }
	on && (/^## / || /^\[[^]]*\]: /) { exit }
	on { print }
' "$file" | sed -e '/./,$!d')
if [ -z "$(printf '%s' "$notes" | tr -d '[:space:]')" ]; then
	echo "$file has no section \"## [$version]\" with text: write it before the release" >&2
	exit 1
fi
printf '%s\n' "$notes"
