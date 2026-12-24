#!/usr/bin/env bash
# Tests for release-notes.sh, check-changelog.sh and platform-changes.sh, run by
# the Repo checks workflow. Each case writes a CHANGELOG and a VERSION to a temporary directory
# and checks the exit status and, for the notes, the exact output.
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
failures=0

pass() { echo "ok   $1"; }
failed() { echo "FAIL $1"; failures=$((failures + 1)); }

# expect_check NAME WANT(0|1) VERSION CHANGELOG_TEXT
expect_check() {
  local name="$1" want="$2" got=0
  printf '%s\n' "$3" > "$tmp/VERSION"
  printf '%s' "$4" > "$tmp/CHANGELOG.md"
  bash "$here/check-changelog.sh" "$tmp/VERSION" "$tmp/CHANGELOG.md" > /dev/null 2>&1 || got=1
  if [ "$got" = "$want" ]; then pass "check: $name"; else failed "check: $name (exit $got, want $want)"; fi
}

# expect_notes NAME VERSION CHANGELOG_TEXT WANT_OUTPUT ("" means it must fail)
expect_notes() {
  local name="$1" out status=0
  printf '%s' "$3" > "$tmp/CHANGELOG.md"
  out="$(bash "$here/release-notes.sh" "$2" "$tmp/CHANGELOG.md" 2> /dev/null)" || status=$?
  if [ -z "$4" ]; then
    if [ "$status" -ne 0 ]; then pass "notes: $name"; else failed "notes: $name (succeeded, want failure)"; fi
  elif [ "$status" -eq 0 ] && [ "$out" = "$4" ]; then
    pass "notes: $name"
  else
    failed "notes: $name (exit $status, output: $out)"
  fi
}

released=$'# Changelog\n\n## [Unreleased]\n\n## [0.2.0] - 2027-01-10\n\n### Added\n\n- B (#2).\n\n## [0.1.0] - 2027-01-03\n\n### Added\n\n- A (#1).\n'

expect_check "nothing released" 0 0.0.0 $'# Changelog\n\n## [Unreleased]\n\n### Added\n\n- A.\n'
expect_check "VERSION matches newest" 0 0.2.0 "$released"
expect_check "VERSION is an older release" 1 0.1.0 "$released"
expect_check "VERSION ahead of CHANGELOG" 1 0.3.0 "$released"
expect_check "0.0.0 with releases" 1 0.0.0 "$released"
expect_check "VERSION not semver" 1 v0.2.0 "$released"
expect_check "VERSION with a leading zero" 1 0.02.0 "$released"
expect_check "Unreleased missing" 1 0.0.0 $'# Changelog\n\n## [0.1.0] - 2027-01-03\n\n- A.\n'
expect_check "Unreleased twice" 1 0.0.0 $'# Changelog\n\n## [Unreleased]\n\n## [Unreleased]\n'
expect_check "heading without date" 1 0.1.0 $'# Changelog\n\n## [Unreleased]\n\n## [0.1.0]\n\n- A.\n'
expect_check "versions out of order" 1 0.1.0 $'# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - 2027-01-03\n\n- A.\n\n## [0.2.0] - 2027-01-10\n\n- B.\n'
expect_check "version listed twice" 1 0.1.0 $'# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - 2027-01-03\n\n- A.\n\n## [0.1.0] - 2027-01-03\n\n- A.\n'
expect_check "newest release empty" 1 0.2.0 $'# Changelog\n\n## [Unreleased]\n\n## [0.2.0] - 2027-01-10\n\n## [0.1.0] - 2027-01-03\n\n- A.\n'

expect_notes "newest section" 0.2.0 "$released" $'### Added\n\n- B (#2).'
expect_notes "last section" 0.1.0 "$released" $'### Added\n\n- A (#1).'
expect_notes "missing version" 0.3.0 "$released" ""
expect_notes "prefix of another version" 0.1.0 $'## [Unreleased]\n\n## [0.1.0.1] - 2027-01-03\n\n- X.\n' ""
expect_notes "empty section" 0.2.0 $'## [Unreleased]\n\n## [0.2.0] - 2027-01-10\n\n\n## [0.1.0] - 2027-01-03\n\n- A.\n' ""
expect_notes "not semver" 0.2 "$released" ""

# expect_build NAME WANT(true|false|error) SETUP_COMMAND
# Runs platform-changes.sh for core in a new repository that holds core/go.mod
# and core/a.go, after committing the change SETUP_COMMAND makes.
expect_build() {
  local name="$1" want="$2" repo got
  repo="$(mktemp -d "$tmp/repo.XXXXXX")"
  got="$(
    cd "$repo" || exit 1
    git init -q .
    git config user.name test
    git config user.email test@example.com
    git config commit.gpgsign false
    mkdir core docs
    echo "module x" > core/go.mod
    echo "package x" > core/a.go
    git add -A && git commit -qm base
    base="$(git rev-parse HEAD)"
    eval "$3"
    git add -A && git commit -qm change
    if EVENT=pull_request BASE_SHA="$base" HEAD_SHA="$(git rev-parse HEAD)" GITHUB_OUTPUT="$repo.out" \
      bash "$here/platform-changes.sh" core > /dev/null 2>&1; then
      sed -n 's/^build=//p' "$repo.out"
    else
      echo error
    fi
  )"
  if [ "$got" = "$want" ]; then pass "platform: $name"; else failed "platform: $name (got $got, want $want)"; fi
}

expect_build "change in core" true 'echo "// x" >> core/a.go'
# shellcheck disable=SC2016 # expanded by expect_build
expect_build "name git would quote" true 'echo "package x" > "core/$(printf "\303\241").go"'
expect_build "change elsewhere" false 'echo x > docs/x.md'
expect_build "file moved out of core" true 'git mv core/a.go docs/a.go'
expect_build "whole module removed" false 'git rm -rq core'
expect_build "go.mod removed, sources left" error 'git rm -q core/go.mod'

if [ "$failures" -ne 0 ]; then
  echo "$failures test(s) failed."
  exit 1
fi
echo "All tests passed."
