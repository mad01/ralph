#!/bin/bash
# Tests notes-fill-release-pr.sh and release-footer.sh. A scratch origin repo
# holds a copy of this repo with sample notes, and a fake gh on PATH answers
# from files, so nothing reaches GitHub. Needs git, jq, make and Go.
#
#   bash .github/scripts/release-scripts-test.sh
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "$here/../.." && pwd)"
BRANCH=release-please--branches--main

scratch=$(mktemp -d "${TMPDIR:-/tmp}/release-scripts-test.XXXXXX")
trap 'rm -rf "$scratch"' EXIT

fail() {
  printf 'FAIL: %s\n' "$1" >&2
  exit 1
}

# No identity, hook or signing key from the machine's git config.
export GIT_CONFIG_GLOBAL="$scratch/gitconfig" GIT_CONFIG_SYSTEM=/dev/null
cat > "$GIT_CONFIG_GLOBAL" << 'CONFIG'
[user]
	name = test
	email = test@example.com
CONFIG

# The fake gh applies --jq to the file for the call, as the real one does.
export FAKE_GH="$scratch/gh" GITHUB_REPOSITORY=o/r
mkdir "$scratch/bin" "$FAKE_GH"
cat > "$scratch/bin/gh" << 'GH'
#!/bin/bash
set -euo pipefail
filter=.
for ((i = 1; i < $#; i++)); do
  if [ "${!i}" = --jq ]; then
    next=$((i + 1))
    filter=${!next}
  fi
done
case "$1 $2" in
  "pr list") jq -r "$filter" "$FAKE_GH/prs.json" ;;
  "release view") jq -r "$filter" "$FAKE_GH/release.json" ;;
  "release edit") cat > "$FAKE_GH/edited.md" ;;
  *) echo "fake gh: unexpected call: $*" >&2; exit 1 ;;
esac
GH
chmod +x "$scratch/bin/gh"
export PATH="$scratch/bin:$PATH"

origin="$scratch/origin.git"
work="$scratch/work"

sample_note() {
  cat > "$work/docs/upgrade-notes/$1.yaml" << NOTE
id: $1
date: 2026-12-28
components: [ralph]
since: [ralph unreleased]
title: A sample change
change: |
  [#1](https://github.com/mad01/ralph/pull/1). A sample change.
run: |
  \`ralph up\`.
verify: |
  \`ralph doctor\` passes.
NOTE
}

commit() {
  git -C "$work" add -A
  git -C "$work" commit --quiet -m "$1"
}

fill() {
  git -C "$work" switch --quiet main
  (cd "$work" && bash "$here/notes-fill-release-pr.sh") > "$scratch/fill.log" 2>&1 ||
    fail "$1: $(cat "$scratch/fill.log")"
}

branch_head() { git -C "$origin" rev-parse "$BRANCH"; }

# expect_filled <note> <entries>: the PR branch has the version in the note,
# and that many entries for it on the page.
expect_filled() {
  local entries
  git -C "$origin" show "$BRANCH:docs/upgrade-notes/$1.yaml" > "$scratch/note"
  grep -qx 'since: \[ralph 9\.9\.9\]' "$scratch/note" || fail "$1 does not name ralph 9.9.9"
  git -C "$origin" show "$BRANCH:docs/UPGRADING.md" > "$scratch/page"
  entries=$(grep -c '^Since: ralph 9\.9\.9' "$scratch/page" || true)
  [ "$entries" -eq "$2" ] || fail "the page holds $entries entries for ralph 9.9.9, want $2"
}

mkdir "$work"
# The files as they are on disk, so uncommitted changes are tested too. git
# still lists a file whose deletion is not staged; tar would fail on it.
(cd "$root" && git ls-files -z --cached --others --exclude-standard |
  while IFS= read -r -d '' file; do
    if [ -e "$file" ]; then printf '%s\0' "$file"; fi
  done | xargs -0 tar -cf -) | tar -xf - -C "$work"
git init --quiet --bare -b main "$origin"
git -C "$work" init --quiet -b main
git -C "$work" remote add origin "$origin"
sample_note first-note
commit "feat: first change"
git -C "$work" push --quiet origin main

# A fork's PR on the same branch name is not the release PR.
echo '[{"number":7,"isCrossRepository":true}]' > "$FAKE_GH/prs.json"
fill "fork PR"
grep -q 'no open release PR' "$scratch/fill.log" || fail "a fork PR was taken for the release PR"

git -C "$work" switch --quiet -c "$BRANCH"
echo '{".":"9.9.9"}' > "$work/.release-please-manifest.json"
commit "chore(main): release 9.9.9"
git -C "$work" push --quiet origin "$BRANCH"
echo '[{"number":8,"isCrossRepository":false}]' > "$FAKE_GH/prs.json"
fill "first fill"
expect_filled first-note 1

before=$(branch_head)
fill "re-run"
[ "$(branch_head)" = "$before" ] || fail "a re-run with nothing new pushed a commit"

# main moves on while release-please leaves the PR branch alone.
git -C "$work" switch --quiet main
sample_note second-note
commit "chore: second change"
git -C "$work" push --quiet origin main
fill "main moved"
expect_filled first-note 2
expect_filled second-note 2

# shellcheck disable=SC2016 # the backticks and the dollar are literal text
line='* costs $5 `now`'
jq -n --arg line "$line" '{body: "## [9.9.9] (2026-12-28)\n\n### Features\n\n\($line)"}' \
  > "$FAKE_GH/release.json"
bash "$here/release-footer.sh" v9.9.9
for want in "$line" '## Upgrading' 'https://github.com/o/r/blob/v9.9.9/docs/UPGRADING.md' \
  'ralph 9.9.9' '--to 9.9.9'; do
  grep -qF -- "$want" "$FAKE_GH/edited.md" || fail "the release notes miss: $want"
done

jq -n --rawfile body "$FAKE_GH/edited.md" '{body: $body}' > "$FAKE_GH/release.json"
rm "$FAKE_GH/edited.md"
bash "$here/release-footer.sh" v9.9.9
[ ! -e "$FAKE_GH/edited.md" ] || fail "a second run edited the release again"

if bash "$here/release-footer.sh" main 2> /dev/null; then
  fail "release-footer.sh accepted a name that is no version tag"
fi

echo "release scripts: all cases pass"
