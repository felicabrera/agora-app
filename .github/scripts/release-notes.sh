#!/usr/bin/env bash
# Prints the notes of one version from CHANGELOG.md: the lines of its
# "## [X.Y.Z]" section, without the heading and without the blank lines around
# them. Fails when the version has no section or the section is empty.
#
# Usage: release-notes.sh VERSION [CHANGELOG]
set -euo pipefail
export LC_ALL=C

version="${1:?usage: release-notes.sh VERSION [CHANGELOG]}"
changelog="${2:-CHANGELOG.md}"

if ! [[ $version =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
  echo "release-notes: '$version' is not MAJOR.MINOR.PATCH" >&2
  exit 1
fi

# A heading is "## [VERSION]" alone or followed by " - DATE". Only the first
# matching section counts; the next "## [" heading ends it.
status=0
section="$(awk -v heading="## [$version]" '
  /^## \[/ {
    if (inside) { exit }
    if (index($0, heading) == 1) {
      rest = substr($0, length(heading) + 1)
      if (rest == "" || rest ~ /^ - /) { inside = 1; found = 1; next }
    }
  }
  inside { print }
  END { if (!found) { exit 3 } }
' "$changelog")" || status=$?

if [ "$status" -eq 3 ]; then
  echo "release-notes: $changelog has no section for $version" >&2
  exit 1
elif [ "$status" -ne 0 ]; then
  echo "release-notes: could not read $changelog" >&2
  exit 1
fi

# Drop the blank lines before and after the content.
section="$(printf '%s\n' "$section" | sed -e '/[^[:space:]]/,$!d')"
section="$(printf '%s\n' "$section" | tac | sed -e '/[^[:space:]]/,$!d' | tac)"
if [ -z "${section//[[:space:]]/}" ]; then
  echo "release-notes: the section for $version in $changelog is empty" >&2
  exit 1
fi
printf '%s\n' "$section"
