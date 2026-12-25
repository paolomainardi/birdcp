#!/bin/sh
# Tests for changelog.sh.
set -eu
cd "$(dirname "$0")"
dir=$(mktemp -d)
trap 'rm -r "$dir"' EXIT

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

cat > "$dir/0.md" <<'MD'
# Changelog

## [Unreleased]

### Added

- First.

[Unreleased]: https://github.com/paolomainardi/birddrop/commits/main
MD

sh changelog.sh release 0.1.0 2026-01-02 "$dir/0.md" > "$dir/1.md"
grep -Fq '## [0.1.0] - 2026-01-02' "$dir/1.md" || fail "heading"
grep -Fq '[0.1.0]: https://github.com/paolomainardi/birddrop/releases/tag/v0.1.0' "$dir/1.md" || fail "first link"
grep -Fq '[Unreleased]: https://github.com/paolomainardi/birddrop/compare/v0.1.0...HEAD' "$dir/1.md" || fail "unreleased link"

[ "$(sh changelog.sh notes 0.1.0 "$dir/1.md")" = "### Added

- First." ] || fail "notes"

awk '{ print } /^## \[Unreleased\]/ { print "\n### Fixed\n\n- Second." }' "$dir/1.md" > "$dir/2.md"
sh changelog.sh release 0.1.1 2026-01-03 "$dir/2.md" > "$dir/3.md"
grep -Fq '[0.1.1]: https://github.com/paolomainardi/birddrop/compare/v0.1.0...v0.1.1' "$dir/3.md" || fail "compare link"
[ "$(sh changelog.sh notes 0.1.1 "$dir/3.md")" = "### Fixed

- Second." ] || fail "second notes"

if sh changelog.sh release 0.1.1 2026-01-03 "$dir/1.md" 2> /dev/null; then fail "empty release accepted"; fi
if sh changelog.sh release 0.1.0 2026-01-03 "$dir/2.md" 2> /dev/null; then fail "duplicate accepted"; fi
if sh changelog.sh release v1 2026-01-03 "$dir/2.md" 2> /dev/null; then fail "bad version accepted"; fi
if sh changelog.sh notes 9.9.9 "$dir/3.md" 2> /dev/null; then fail "missing notes accepted"; fi
echo "changelog: ok"
