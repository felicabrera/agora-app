#!/usr/bin/env bash
# Checks that VERSION and CHANGELOG.md agree, so a promotion to main can always
# be released:
#   - VERSION is MAJOR.MINOR.PATCH, with nothing around it but surrounding
#     whitespace; 0.0.0 means nothing has been released yet;
#   - CHANGELOG.md has exactly one "## [Unreleased]" heading, and it is the
#     first section;
#   - every release heading is "## [X.Y.Z] - YYYY-MM-DD", each version appears
#     once and versions go from newest to oldest;
#   - with VERSION 0.0.0 there is no release section; otherwise the newest
#     release section is VERSION and has notes.
#
# Usage: check-changelog.sh [VERSION_FILE] [CHANGELOG]
set -euo pipefail
export LC_ALL=C

version_file="${1:-VERSION}"
changelog="${2:-CHANGELOG.md}"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
semver='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
fail() { echo "::error::$*"; exit 1; }

[ -f "$version_file" ] || fail "$version_file does not exist."
[ -f "$changelog" ] || fail "$changelog does not exist."
if [ "$(wc -c < "$version_file")" -ne "$(tr -d '\000' < "$version_file" | wc -c)" ]; then
  fail "$version_file contains a NUL byte."
fi
version="$(< "$version_file")"
version="${version#"${version%%[![:space:]]*}"}"
version="${version%"${version##*[![:space:]]}"}"
[[ $version =~ $semver ]] || fail "$version_file is not MAJOR.MINOR.PATCH."

mapfile -t headings < <(grep -E '^## ' "$changelog" || true)
[ "${#headings[@]}" -gt 0 ] || fail "$changelog has no sections."
[ "${headings[0]}" = "## [Unreleased]" ] || fail "The first section of $changelog must be '## [Unreleased]'."

releases=()
for heading in "${headings[@]:1}"; do
  [ "$heading" != "## [Unreleased]" ] || fail "$changelog has more than one '## [Unreleased]'."
  if ! [[ $heading =~ ^##\ \[([0-9]+\.[0-9]+\.[0-9]+)\]\ -\ [0-9]{4}-[0-9]{2}-[0-9]{2}$ ]]; then
    fail "Release heading '$heading' is not '## [X.Y.Z] - YYYY-MM-DD'."
  fi
  v="${BASH_REMATCH[1]}"
  [[ $v =~ $semver ]] || fail "Release heading '$heading' is not a valid version."
  releases+=("$v")
done

previous=""
for v in "${releases[@]}"; do
  if [ -n "$previous" ]; then
    [ "$v" != "$previous" ] || fail "$changelog lists $v twice."
    newest="$(printf '%s\n' "$v" "$previous" | sort -V | tail -n 1)"
    [ "$newest" = "$previous" ] || fail "$changelog lists $v after $previous; newest goes first."
  fi
  previous="$v"
done

if [ "$version" = 0.0.0 ]; then
  [ "${#releases[@]}" -eq 0 ] || fail "$version_file is 0.0.0 but $changelog has releases; set it to ${releases[0]}."
  echo "No release yet (VERSION 0.0.0)."
  exit 0
fi
[ "${#releases[@]}" -gt 0 ] || fail "$version_file is $version but $changelog has no release section."
[ "${releases[0]}" = "$version" ] || fail "$version_file is $version but the newest release in $changelog is ${releases[0]}."
bash "$here/release-notes.sh" "$version" "$changelog" > /dev/null
echo "VERSION $version matches the newest release in $changelog."
