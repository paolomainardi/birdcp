#!/bin/sh
# Usage:
#   changelog.sh notes <version> <file>          print the notes of a version
#   changelog.sh release <version> <date> <file> print the file with the
#                                                Unreleased notes moved to it
set -eu

repo=https://github.com/paolomainardi/birddrop

die() {
  echo "changelog: $*" >&2
  exit 1
}

# Prints the body of one section, without leading and trailing blank lines.
section() {
  awk -v want="## [$1]" '
    /^## \[/ || /^\[[^]]+\]: / { inside = (index($0, want) == 1); next }
    inside && (started || NF) {
      started = 1
      if (NF) { printf "%s%s\n", blank, $0; blank = "" } else blank = blank "\n"
    }
  ' "$2"
}

valid() {
  echo "$1" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$' ||
    die "\"$1\" is not a version such as 1.2.3"
}

case "${1:-}" in
  notes)
    valid "$2"
    notes=$(section "$2" "$3")
    [ -n "$notes" ] || die "no notes for $2 in $3"
    printf '%s\n' "$notes"
    ;;
  release)
    version=$2 date=$3 file=$4
    valid "$version"
    [ -n "$(section Unreleased "$file")" ] || die "nothing under [Unreleased] in $file"
    ! grep -Fq "## [$version]" "$file" || die "$version is already in $file"
    previous=$(sed -n 's/^## \[\([0-9][^]]*\)\].*/\1/p' "$file" | head -n 1)
    if [ -n "$previous" ]; then
      link="$repo/compare/v$previous...v$version"
    else
      link="$repo/releases/tag/v$version"
    fi
    awk -v version="$version" -v date="$date" -v repo="$repo" -v link="$link" '
      /^## \[Unreleased\]/ { print; print ""; print "## [" version "] - " date; next }
      /^\[Unreleased\]: / {
        print "[Unreleased]: " repo "/compare/v" version "...HEAD"
        print "[" version "]: " link
        next
      }
      { print }
    ' "$file"
    ;;
  *)
    die "unknown command \"${1:-}\""
    ;;
esac
