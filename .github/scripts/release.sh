#!/usr/bin/env bash
# Publishes the GitHub Release for a push to main, so nobody has to run anything
# by hand. The Release workflow runs it on every push to main. It follows the
# same rules as the release script of felicabrera/agora, without the back-fill.
#
# The version is the one in VERSION on the pushed commit, with that version's
# section of CHANGELOG.md as notes. VERSION 0.0.0 means nothing has been released
# yet, and the script does nothing. A version whose Release exists is left alone,
# and its tag must be in the history of the pushed commit, so a promotion without
# a bump does nothing.
#
# The tag is created on the commit through the API. The Release is created as a
# draft, with its id read from the answer of the create (never from the tag), and
# the tag is read again: if it does not name the commit, the draft is deleted by
# its id and the script fails, so nothing is published without being verified.
# Only then is the draft published, and the tag is read once more; if it moved
# meanwhile, that Release is deleted by its id too. The tag is always kept.
#
# Latest: a Release is always created and published with make_latest=false. Only
# ensure_latest marks the latest, and only a version whose tag is in main: the
# newest published version is made the latest if it is not. A newer latest (a
# vMAJOR.MINOR.PATCH tag) is never demoted. The state is read again after each
# change, up to three times, and the script fails if the latest still is not the
# newest version.
#
# A Release counts as missing only when GitHub answers "release not found"; any
# other error from the lookup stops the script. Any draft with a
# vMAJOR.MINOR.PATCH tag is an error, before anything is touched: it has to be
# published or deleted by hand, so no old draft stays forgotten.
#
# Inputs, all from the environment: REPO (owner/name), REF (the pushed ref),
# PUSHED_COMMIT, and GH_TOKEN for gh. VERSION_FILE and CHANGELOG_FILE override
# VERSION and CHANGELOG.md.
set -euo pipefail
# In the C locale [:space:] is exactly the six ASCII whitespace characters.
export LC_ALL=C

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

if [ "$REF" != refs/heads/main ]; then
  echo "::error::Releases are only published from main."
  exit 1
fi

# Only the surrounding ASCII whitespace is trimmed, so a VERSION with spaces or
# lines inside is rejected below. A NUL byte is rejected before the file is read:
# bash drops it silently, and the file would pass as another.
version_file="${VERSION_FILE:-VERSION}"
if [ "$(wc -c < "$version_file")" -ne "$(tr -d '\000' < "$version_file" | wc -c)" ]; then
  echo "::error::VERSION contains a NUL byte."
  exit 1
fi
version="$(< "$version_file")"
version="${version#"${version%%[![:space:]]*}"}"
version="${version%"${version##*[![:space:]]}"}"
changelog="${CHANGELOG_FILE:-CHANGELOG.md}"

semver='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
if ! [[ $version =~ $semver ]]; then
  echo "::error::The version is not MAJOR.MINOR.PATCH."
  exit 1
fi
if ! [[ $PUSHED_COMMIT =~ ^([0-9a-f]{40}|[0-9a-f]{64})$ ]]; then
  echo "::error::The commit is not a full SHA-1 or SHA-256 commit id."
  exit 1
fi
if [ "$version" = 0.0.0 ]; then
  echo "::notice::VERSION is 0.0.0: nothing has been released yet."
  exit 0
fi

tag="v$version"
notes="$(mktemp)"
trap 'rm -f "$notes"' EXIT

# The published versions, one per line, without the v: no drafts or
# prereleases, and only tags of the form vMAJOR.MINOR.PATCH.
published_versions() {
  gh api "repos/$REPO/releases?per_page=100" --paginate --jq '.[] | select(.draft == false and .prerelease == false) | .tag_name | select(test("^v(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)$")) | ltrimstr("v")'
}

# ensure_latest VERSION: the newest published version, VERSION included, is the
# latest Release; if it is not, it is made so. A repository with no latest
# Release answers HTTP 404, which counts as none; any other failure of that
# lookup stops the script.
ensure_latest() {
  local round published highest current out mainstatus
  for round in 1 2 3 4; do
    published="$(published_versions)"
    # shellcheck disable=SC2086 # one version per line, split on purpose
    highest="$(printf '%s\n' "$1" $published | sort -V | tail -n 1)"
    current=""
    if out="$(gh api "repos/$REPO/releases/latest" --jq .tag_name 2>&1)"; then
      current="$out"
    else
      case "$out" in
        *"HTTP 404"*) ;;
        *)
          echo "::error::Could not read the latest Release: ${out%%$'\n'*}"
          exit 1
          ;;
      esac
    fi
    if [[ $current == v* ]] && [[ ${current#v} =~ $semver ]] && [ "${current#v}" != "$highest" ] \
       && [ "$(printf '%s\n' "${current#v}" "$highest" | sort -V | tail -n 1)" = "${current#v}" ]; then
      echo "::notice::$current is newer than v$highest and stays the latest."
      return 0
    fi
    if [ "$current" = "v$highest" ]; then
      return 0
    fi
    # The fourth round only checks: three edits is all it takes to give up.
    if [ "$round" -eq 4 ]; then
      break
    fi
    # Only a Release whose tag is in main can be the latest.
    mainstatus="$(gh api "repos/$REPO/compare/v$highest...main" --jq .status)"
    case "$mainstatus" in
      identical | ahead) ;;
      *)
        echo "::warning::v$highest is the newest published version but its tag is not in main; the latest is not changed."
        return 0
        ;;
    esac
    echo "Marking v$highest as the latest Release."
    gh release edit "v$highest" --repo "$REPO" --latest
    echo "::notice::v$highest is the newest published version; marked as the latest (round $round)."
  done
  echo "::error::v$highest is the newest published version but the latest is still '${current:-none}' after three attempts."
  exit 1
}

echo "Checking that no Release is a draft."
out="$(gh api "repos/$REPO/releases?per_page=100" --paginate --jq '.[] | select(.draft) | .tag_name | select(test("^v(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)$"))')"
if [ -n "$out" ]; then
  echo "::error::There is a draft Release (${out%%$'\n'*}). Publish or delete it, then rerun."
  exit 1
fi

# A failed lookup is not a missing Release: only "release not found" is.
echo "Looking up the Release of $tag (commit $PUSHED_COMMIT)."
release_exists=false
if out="$(gh release view "$tag" --repo "$REPO" --json isDraft --jq .isDraft 2>&1)"; then
  if [ "$out" = true ]; then
    echo "::error::$tag exists as a draft Release. Publish or delete it, then rerun."
    exit 1
  fi
  release_exists=true
else
  case "$out" in
    *"release not found"*) ;;
    *)
      echo "::error::Could not look up the Release of $tag: ${out%%$'\n'*}"
      exit 1
      ;;
  esac
fi

if [ "$release_exists" = true ]; then
  status="$(gh api "repos/$REPO/compare/$tag...$PUSHED_COMMIT" --jq .status)"
  case "$status" in
    identical | ahead) ;;
    *)
      echo "::error::$tag is published but is not in the history of $PUSHED_COMMIT."
      exit 1
      ;;
  esac
  echo "::notice::$tag is already published."
  ensure_latest "$version"
  exit 0
fi

# Any lookup that fails stops the script, so only a tag GitHub confirms is
# missing lets it create one. A tag without a Release (an interrupted
# publication) must point at the pushed commit, and the Release is created on it.
tag_refs="$(gh api "repos/$REPO/git/matching-refs/tags/$tag" --jq "[.[] | select(.ref == \"refs/tags/$tag\")] | length")"
case "$tag_refs" in
  0) tag_exists=false ;;
  1) tag_exists=true ;;
  *)
    echo "::error::Could not tell whether $tag exists."
    exit 1
    ;;
esac
if [ "$tag_exists" = true ]; then
  tagged="$(gh api "repos/$REPO/commits/$tag" --jq .sha)"
  if [ "$tagged" != "$PUSHED_COMMIT" ]; then
    echo "::error::$tag already exists on another commit."
    exit 1
  fi
fi

echo "Writing the notes of $tag from $changelog."
bash "$here/release-notes.sh" "$version" "$changelog" > "$notes"

if [ "$tag_exists" = false ]; then
  echo "Creating the tag $tag on $PUSHED_COMMIT."
  gh api --method POST "repos/$REPO/git/refs" -f ref="refs/tags/$tag" -f sha="$PUSHED_COMMIT" > /dev/null
fi
echo "Creating the draft Release of $tag."
release_id="$(gh api -X POST "repos/$REPO/releases" -f tag_name="$tag" -f name="$tag" -F body=@"$notes" -F draft=true -f make_latest=false --jq .id)"

bound=""
bound="$(gh api "repos/$REPO/commits/$tag" --jq .sha)" || bound=""
if [ "$bound" != "$PUSHED_COMMIT" ]; then
  gh api -X DELETE "repos/$REPO/releases/$release_id" > /dev/null
  echo "::error::$tag does not point at $PUSHED_COMMIT; the draft Release was deleted and the tag kept."
  exit 1
fi
echo "Publishing the Release of $tag."
gh api -X PATCH "repos/$REPO/releases/$release_id" -F draft=false -f make_latest=false > /dev/null

if ! bound="$(gh api "repos/$REPO/commits/$tag" --jq .sha)"; then
  echo "::error::Could not verify $tag after publishing; check that it points at $PUSHED_COMMIT."
  exit 1
fi
if [ "$bound" != "$PUSHED_COMMIT" ]; then
  gh api -X DELETE "repos/$REPO/releases/$release_id" > /dev/null
  echo "::error::$tag does not point at $PUSHED_COMMIT after publishing; the Release was deleted and the tag kept."
  exit 1
fi
echo "::notice::Published $tag on $PUSHED_COMMIT."
ensure_latest "$version"
