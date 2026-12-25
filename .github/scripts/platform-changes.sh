#!/usr/bin/env bash
# Decides whether a platform CI job builds, and writes build=true or build=false
# to $GITHUB_OUTPUT.
#
# It builds only when the platform's project exists and, on a pull request, when
# the pull request changes that platform's folder or the files given after it
# (its workflow). On a push to development or main it builds whenever the
# project exists, so every merged state is built at least once.
#
# The job that runs this always reports a conclusion, so the aggregate job of
# each workflow is safe to require as a status check. A `paths:` filter on the
# workflow would leave the check missing on pull requests that do not touch the
# platform, and the pull request could never merge.
#
# Usage: platform-changes.sh ios|android|core [EXTRA_PATH...]
# Environment: EVENT, and on pull requests BASE_SHA and HEAD_SHA.
set -euo pipefail
export LC_ALL=C

platform="${1:?usage: platform-changes.sh ios|android|core [EXTRA_PATH...]}"
shift
output="${GITHUB_OUTPUT:-/dev/stdout}"

case "$platform" in
  ios)
    # An .xcworkspace inside an .xcodeproj is Xcode's own and does not count.
    project="$(find ios \( -name '*.xcodeproj' -o -name '*.xcworkspace' \) -not -path '*/*.xcodeproj/*' -print -quit 2> /dev/null || true)"
    ;;
  core)
    project=""
    # No Go sources at all means the module was retired. Sources without their
    # go.mod are an incomplete change, which must not pass as "nothing to build".
    if [ -f core/go.mod ]; then
      project=core/go.mod
    elif [ -n "$(find core -name '*.go' -print -quit 2> /dev/null || true)" ]; then
      echo "::error::core/ has Go sources but no go.mod. Restore it, or remove the whole module."
      exit 1
    fi
    ;;
  android)
    project=""
    if [ -f android/gradlew ]; then project=android/gradlew; fi
    ;;
  *)
    echo "::error::Unknown platform '$platform'."
    exit 1
    ;;
esac

if [ -z "$project" ]; then
  echo "::notice::No $platform project yet; the job reports success without building."
  echo "build=false" >> "$output"
  exit 0
fi

if [ "${EVENT:-}" != pull_request ]; then
  echo "build=true" >> "$output"
  exit 0
fi

for sha in "${BASE_SHA:-}" "${HEAD_SHA:-}"; do
  if ! [[ $sha =~ ^([0-9a-f]{40}|[0-9a-f]{64})$ ]]; then
    echo "::error::BASE_SHA and HEAD_SHA must be full commit SHAs (SHA-1 or SHA-256)."
    exit 1
  fi
done

# NUL separated, so that names git would quote (accents, spaces) still match,
# and without rename detection, so that a file moved out of the folder counts.
changed="$(mktemp)"
trap 'rm -f "$changed"' EXIT
git diff --name-only --no-renames -z "$BASE_SHA...$HEAD_SHA" > "$changed"
build=false
while IFS= read -r -d '' path; do
  [ -n "$path" ] || continue
  if [[ $path == "$platform"/* ]]; then build=true; break; fi
  for extra in "$@"; do
    if [ "$path" = "$extra" ]; then build=true; break 2; fi
  done
done < "$changed"

if [ "$build" = false ]; then
  echo "::notice::This pull request does not change $platform/; the job reports success without building."
fi
echo "build=$build" >> "$output"
