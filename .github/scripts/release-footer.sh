#!/bin/bash
# Appends the upgrade pointer to the notes of the GitHub Release <tag>. The
# text covers a release with upgrade steps and one without. A release that has
# the section is left alone, so a re-run adds nothing.
#
#   GITHUB_REPOSITORY=<owner>/<repo> .github/scripts/release-footer.sh vX.Y.Z
set -euo pipefail

: "${GITHUB_REPOSITORY:?GITHUB_REPOSITORY must name the repo as owner/repo}"
tag=${1:?usage: release-footer.sh vX.Y.Z}
if ! [[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "::error::'$tag' is not a vX.Y.Z tag" >&2
  exit 1
fi
version=${tag#v}

body=$(gh release view "$tag" --repo "$GITHUB_REPOSITORY" --json body --jq .body)
if tr -d '\r' <<< "$body" | grep -x '## Upgrading' > /dev/null; then
  echo "the notes of $tag already have the Upgrading section"
  exit 0
fi

gh release edit "$tag" --repo "$GITHUB_REPOSITORY" --notes-file - << NOTES
$body

## Upgrading

Steps to run after updating to this release are the entries in [docs/UPGRADING.md](https://github.com/$GITHUB_REPOSITORY/blob/$tag/docs/UPGRADING.md) whose \`Since:\` line names \`ralph $version\`. In a ralph checkout, \`ralph notes show --component ralph --from <old version> --to $version\` lists them. No such entry means this release needs no upgrade steps.
NOTES
