#!/bin/bash
# Puts the upgrade notes of the next release into the open release PR: writes
# the PR's version into the notes that say "ralph unreleased", rebuilds
# docs/UPGRADING.md, and pushes the result to the PR branch. The release
# workflow runs it from the repo root after release-please, on a checkout with
# full history, a git identity and an App token: a push made with GITHUB_TOKEN
# would not run ci.yml on the PR.
#
# release-please rebuilds the branch from main when it updates the PR, which
# drops an earlier fill, and leaves the branch alone when main gained only
# commits that cut no release. So this runs on every push to main: it merges
# main into the branch when the branch is behind, then fills again.
#
#   GITHUB_REPOSITORY=<owner>/<repo> .github/scripts/notes-fill-release-pr.sh
set -euo pipefail

: "${GITHUB_REPOSITORY:?GITHUB_REPOSITORY must name the repo as owner/repo}"
BRANCH=release-please--branches--main

# A fork can use the same branch name, so only a PR from this repo counts.
pr=$(gh pr list --repo "$GITHUB_REPOSITORY" --head "$BRANCH" --state open \
  --json number,isCrossRepository \
  --jq 'map(select(.isCrossRepository == false))[0].number // empty')
if [ -z "$pr" ]; then
  echo "no open release PR; nothing to fill"
  exit 0
fi

git fetch --quiet origin \
  "+refs/heads/main:refs/remotes/origin/main" \
  "+refs/heads/$BRANCH:refs/remotes/origin/$BRANCH"
git switch --quiet -C "$BRANCH" "origin/$BRANCH"
git merge --quiet --no-edit origin/main

version=$(jq -er '.["."]' .release-please-manifest.json)
make notes-release VERSION="$version"
git add -A -- docs/upgrade-notes docs/UPGRADING.md
if ! git diff --cached --quiet; then
  git commit --quiet -m "docs: fill ralph $version into the upgrade notes"
fi

if [ "$(git rev-parse HEAD)" = "$(git rev-parse "origin/$BRANCH")" ]; then
  echo "release PR #$pr already holds the notes of $version"
  exit 0
fi
git push --quiet origin "$BRANCH"
echo "pushed the notes of $version to release PR #$pr"
