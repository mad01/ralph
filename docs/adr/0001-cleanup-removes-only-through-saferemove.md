# ADR-0001: Cleanup removes only through SafeRemove, and never a path the config still declares

**Date:** 2026-12-06
**Status:** Accepted

**Scope:** `internal/cleanup`, `internal/state` (`safe_delete.go`, `AllPaths`), `cmd/ralph/commands/cmd_clean.go`. Recorded from the code on 2026-12-06; the decision is older.

## Context

Cleanup is the one part of ralph that deletes files in `$HOME`. It diffs
the manifest the last run recorded against the manifest the active config
would produce, and every recorded artifact missing from the second is an
orphan.

`state.Diff` keys orphans by recipe name. When a recipe was renamed, or a
path moved between recipes, a path the config still declared looked like
an orphan of the old name. Before #15 this deleted package binaries,
including the running `ralph` binary in the middle of a run. `SafeRemove`
had no guard against deleting itself, and its only prefix rail was
`$HOME`. #15 protected still-declared `install_paths` and added the
self-delete guard. #18 widened the protection to every filesystem path a
recipe declares, and #49 added the paths of items that sit straight in
`config.toml` with no owner recipe.

The alternatives were not recorded.

## Decision

- Every removal goes through `state.SafeRemove`. It refuses a path with
  glob characters, a relative path, and a path outside `$HOME`. It checks
  that the entry on disk still has the kind the manifest recorded, and it
  removes a directory only when it is empty.
- `SafeRemove` refuses the running `ralph` binary and any symlink that
  resolves to it (`ErrSelfDelete`). The guard sits at the lowest level so
  it covers every kind and every caller.
- Cleanup never removes a path the active config still declares, whichever
  recipe the previous state put it under. `cleanup.ProtectedPaths` builds
  the set: `RecipeState.AllPaths` of the intended manifest plus the
  ownerless paths `apply.IntendedManifest` returns.
- The protected set is taken from the full intended manifest, before
  `ralph clean --recipe` narrows the diff and before any orphan is carried
  into it. A carried path is not "still declared".
- Repos and package clones are never removed. Cleanup logs them as
  abandoned, because a git checkout may hold uncommitted work.

## Consequences

- A recipe can be renamed, or a path moved to another recipe or into
  `config.toml`, without cleanup deleting it.
- A refused or failed removal is logged, and the path is tracked again so
  the next run retries it (`RecipeState.MergeRetry`).
- Repos and package clones of a removed recipe stay on disk until the user
  deletes them. The log line gives the command.
- A path outside `$HOME` is never removed by cleanup, even when a recipe
  declared it.
