#!/bin/sh
# Opens the pull request that moves the Unreleased notes to a version.
set -eu
version=$1
cd "$(dirname "$0")/.."
[ -z "$(git status --porcelain)" ] || { echo "commit or stash your changes first" >&2; exit 1; }
git fetch --quiet origin main
git switch --quiet --create "release/v$version" origin/main
new=$(mktemp)
trap 'rm -f "$new"' EXIT
sh scripts/changelog.sh release "$version" "$(date -u +%Y-%m-%d)" CHANGELOG.md > "$new"
cat "$new" > CHANGELOG.md
git commit --quiet --message "chore: release $version" CHANGELOG.md
git push --quiet --set-upstream origin "release/v$version"
sh scripts/changelog.sh notes "$version" CHANGELOG.md |
  gh pr create --base main --title "chore: release $version" --body-file -
