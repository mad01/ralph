# Releasing

Releases cut themselves on merge to main, with no manual tagging.
[release-please](https://github.com/googleapis/release-please) reads the
conventional commits on main and keeps one release PR open while there are
releasable changes. When that PR merges, `.github/workflows/release.yml` tags
`vX.Y.Z`, creates the GitHub Release, and builds, signs and uploads the binary.

## Version bumps

- `fix:` bumps the patch version.
- `feat:` bumps the minor version.
- `feat!:` (or a `BREAKING CHANGE:` footer) bumps the major version. From 0.x
  that is 1.0.0.
- `chore:`, `docs:`, `ci:`, `test:` and the like cut no release.

The current version lives in `.release-please-manifest.json`. release-please
owns it and `CHANGELOG.md`; don't edit either by hand.

Squash is the default merge: the commit release-please reads is then the PR's
own commit, or the PR title when the PR has several commits. Give both the right
type. A rebase merge keeps each commit, and release-please reads each one.

## The release PR

1. A releasable commit merges to main.
2. release-please opens or updates the release PR, with the version bump and the
   new `CHANGELOG.md` entry.
3. The `release-pr-notes` job adds the upgrade notes to that PR. It runs
   `make notes-release VERSION=X.Y.Z`, which writes the version into each note
   in `docs/upgrade-notes/` that says `ralph unreleased` and rebuilds
   `docs/UPGRADING.md`. It runs on every push to main, because release-please
   drops the commit when it rebuilds the branch.
4. The `release-pr-automerge` job turns on auto-merge, so the PR lands once
   `ci-ok` passes. On a release PR, CI also checks that step 3 is done, so a
   release never ships unfilled notes. Until the notes commit arrives, that
   check can be red. Turning auto-merge off on the PR holds the release until
   the next push to main that updates it.
5. The merge tags `vX.Y.Z` and creates the GitHub Release. The `artifacts` job
   uploads the binary, and the `release-footer` job ends the release notes with
   a link to `docs/UPGRADING.md` at the tag.

When `release-pr-notes` fails, rerun it. By hand, on the release PR's branch:
run the `make` command from step 3, commit and push.

To rebuild the assets of a release that exists, run the `release` workflow by
hand (Actions, release, Run workflow) on main with the tag, e.g. `v0.6.0`.

## Artifacts

Each release carries:

- `ralph_X.Y.Z_darwin_arm64.tar.gz`: the binary, `README.md` and `LICENSE`. The
  binary is built on a macOS arm64 runner with `-trimpath` and `CGO_ENABLED=0`.
- `checksums.txt`: the sha256 of the tarball.
- `checksums.txt.bundle`: a cosign keyless signature over `checksums.txt`,
  signed with the workflow's GitHub OpenID Connect (OIDC) identity.

Releases up to 0.5.0 have no signature, and their checksums file is
`ralph_X.Y.Z_checksums.txt`.

The build sets the four `internal/buildinfo` variables the Makefile sets, with
release values:

| Variable | Release build |
|---|---|
| `Version` | `X.Y.Z`, no leading `v` (docs/adr/0009); a local build sets the short sha |
| `Commit` | the full sha the tag points at |
| `Tag` | `vX.Y.Z` |
| `BuildTime` | UTC, RFC 3339 |

`ralph version -o json` prints all four.

## Verifying a download

```sh
cosign verify-blob \
  --bundle checksums.txt.bundle \
  --certificate-identity 'https://github.com/mad01/ralph/.github/workflows/release.yml@refs/heads/main' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt

shasum -a 256 -c checksums.txt
```

The first command proves this repo's release workflow, run from main, produced
`checksums.txt`. The second proves the tarball matches it.

## Repo settings and secrets

The workflows depend on this repo configuration:

- Auto-merge on, or the `release-pr-automerge` job fails.
- Squash and rebase merges only.
- `ci-ok` is the one required check on `main`. It fails when any CI job fails. A
  skipped job passes, which is how a PR gets by without the Docker integration
  suites: they run on main only.
- Two secrets in the `release` environment (Settings, Environments):
  `RELEASE_APP_ID` and `RELEASE_APP_PRIVATE_KEY`. The environment runs from
  `main` only, so a workflow on another branch cannot read the key.
- Private vulnerability reporting on: `SECURITY.md` sends reports there.

The secrets belong to a GitHub App. The release jobs that touch the PR use a
token minted from it, not `GITHUB_TOKEN`: a PR or commit made with the default
token never runs `ci.yml`, so `ci-ok` would never report.

To set up the App (again, if it is ever lost):

1. Create a GitHub App under the account that owns the repo. Turn the webhook
   off and limit it to this account.
2. Give it repository permissions Contents, Pull requests and Issues, all
   read-write. Issues is for release-please's labels.
3. Note the App ID and generate a private key (a `.pem` file).
4. Install the App on this repo.
5. Store the App ID as `RELEASE_APP_ID` and the whole `.pem`, `BEGIN` and `END`
   lines included, as `RELEASE_APP_PRIVATE_KEY`, both in the `release`
   environment.

## Where release-please starts

release-please reads the commits after the newest GitHub Release whose tag
matches `.release-please-manifest.json`. The first manifest says `0.5.0`, and
`v0.5.0` is the last release tagged by hand, so nothing older is released twice.
