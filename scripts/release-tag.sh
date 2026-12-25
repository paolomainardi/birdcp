#!/bin/sh
# Tags main with a version whose notes are merged. The tag starts the release.
set -eu
version=$1
cd "$(dirname "$0")/.."
git fetch --quiet --tags origin main
changelog=$(mktemp)
trap 'rm -f "$changelog"' EXIT
git show origin/main:CHANGELOG.md > "$changelog"
sh scripts/changelog.sh notes "$version" "$changelog" > /dev/null
git tag --annotate "v$version" --message "birddrop $version" origin/main
git push origin "refs/tags/v$version"
