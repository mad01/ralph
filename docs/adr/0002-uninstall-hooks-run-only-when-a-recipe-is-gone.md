# ADR-0002: Uninstall hooks run only when a recipe is gone entirely

**Date:** 2026-12-06
**Status:** Accepted

**Scope:** `internal/state` (`RecipeArtifacts`, `Diff`, `CarryOrphans`, `MergeRetry`), `internal/cleanup/remove.go`, `internal/apply/manifest.go`, `cmd/ralph/commands/cmd_clean.go`. Recorded from the code on 2026-12-06; the decision is older.

## Context

A recipe can declare `pre_uninstall` and `post_uninstall` commands. They
tear down state ralph does not track as an artifact: a registered MCP
server, a service in a process manager, git hooks. A hook may remove a
whole service or delete its data directory.

#13 brought the hooks back after `ralph down` was removed, and ran them
from the cleanup diff. At cleanup time the recipe can no longer be read:
a disabled recipe is skipped at load, and a deleted one has no
`recipe.toml`. Before #18, a recipe that only dropped one artifact also
fired its hooks, which tore down a live service on an unrelated edit.

The alternatives were not recorded.

## Decision

- Every apply stores each loaded recipe's hook commands in `.recipe_state`
  (`SetUninstallHooks`), in the order the recipe lists them. They are never
  sorted or deduped.
- `state.Diff` attaches the hooks only to a recipe that is absent from the
  intended manifest. A recipe still present that dropped an artifact gets
  no hooks.
- `pre_uninstall` runs before any artifact is removed and `post_uninstall`
  after, for both `delete` and `abandon` recipes.
- A hook that fails is a warning. It does not stop cleanup or change the
  exit code. Removing the artifacts comes first; the external state a hook
  touches is best effort.
- Hooks run once per removal:
  - A path whose removal failed is tracked again without the hooks
    (`MergeRetry`), so the retry does not run them a second time.
  - A run that removes nothing keeps a gone recipe whole in the state,
    hooks included, marked `pending_removal` (`CarryOrphans`). The next
    cleanup runs them.
  - `ralph clean --recipe X` saves the state with only X's entry replaced
    (`scopedState`), so X's hooks do not run again on the next cleanup.

## Consequences

- The commands that run are the ones the last apply stored, not what the
  recipe file says now.
- A hook that fails is not run again.
- Editing a recipe that is still active never runs its uninstall hooks,
  whatever it drops.
