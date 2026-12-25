#!/bin/sh
# Tags main with a version whose notes are merged, once CI has passed there.
# The tag starts the release.
set -eu
version=$1
cd "$(dirname "$0")/.."
git fetch --quiet --tags origin main
changelog=$(mktemp)
trap 'rm -f "$changelog"' EXIT
git show origin/main:CHANGELOG.md > "$changelog"
sh scripts/changelog.sh notes "$version" "$changelog" > /dev/null
commit=$(git rev-parse origin/main)
echo "waiting for CI on main for $commit"
run=$(gh run list --workflow ci.yml --branch main --event push --commit "$commit" --limit 1 --json databaseId --jq '.[0].databaseId // empty')
[ -n "$run" ] || { echo "CI has not started for $commit, try again in a moment" >&2; exit 1; }
gh run watch "$run" --exit-status --interval 20 > /dev/null || { echo "CI did not pass: gh run view $run" >&2; exit 1; }
git tag --annotate "v$version" --message "birdcp $version" "$commit"
git push origin "refs/tags/v$version"
