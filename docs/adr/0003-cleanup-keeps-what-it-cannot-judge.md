# ADR-0003: Cleanup freezes or carries what it cannot judge instead of removing it

**Date:** 2026-12-06
**Status:** Accepted

**Scope:** `internal/cleanup` (`Record`, `SkipRecord`, `settleOrphans`, `frozen.go`), `internal/state` (`CarryOrphans`), `internal/apply/manifest.go`, `internal/config` (`HostFilteredRecipes`, `ProfileFilteredRecipeSources`, `MissingRecipeDirs`). Recorded from the code on 2026-12-06; the decision is older.

## Context

An orphan is a recorded artifact that the intended manifest no longer
declares. That is only true when the intended manifest is complete. Some
runs cannot know:

- A `dirs_mirror` source a recipe owns cannot be read, so its artifacts
  cannot be listed.
- A recipe belongs to another host or machine profile, or comes from a
  recipe source gated to another profile (#25, #37).
- A recipes directory is missing: the dotfiles repo moved or its disk is
  not mounted, or a recipe source is not cloned. It loads as zero recipes
  (#49).
- A sync step failed earlier in the same `ralph up`, so the config on disk
  may be stale or partial (#49).

Before #18 the state was saved only under `--enable-cleanup`, so a recipe
added and removed between two cleanup runs was never seen. #18 saved it on
every apply. #49 then kept the orphans of a run that removes nothing, so
the next cleanup still finds them.

The alternatives were not recorded.

## Decision

- A manifest that cannot be built is never diffed and never saved
  (`cleanup.SkipRecord`). Diffing it would make live artifacts look like
  orphans, and saving it would replace a good baseline.
- These recipes are frozen: their previous entries are carried into the
  intended manifest untouched, so they are never orphans
  (`cleanup.KeepFrozenRecipes`, shared by `ralph up` and `ralph clean`):
  - a recipe filtered out by host or profile;
  - every recipe recorded from a recipe source gated out by profile;
  - every recipe recorded from a recipes directory discovery found
    missing.
- A recipe freezes by the source recorded with it (`recipe_source`), not
  by a name prefix. Local recipes record an empty source. The one
  exception is state from before sources were recorded (version 0), which
  is matched by the `<source>/` prefix once and then saved with its source.
- A missing recipes directory whose recipes were kept prints a warning on
  stderr. The hint depends on the origin: local `recipes/` or a recipe
  source.
- A failed sync in the same `ralph up` skips orphan removal with a warning
  in the Cleanup phase. The state is still saved.
- The state is saved on every apply that is not a dry run. A run that
  removes nothing (cleanup off, or a failed sync) carries the orphans into
  the saved state (`RecipeState.CarryOrphans`).

## Consequences

- Artifacts of a frozen recipe stay on disk until the recipe applies again
  or the cause is fixed. To let cleanup go on, create an empty local
  `recipes/` directory or set `auto_discover = false`, clone the source
  with a real `ralph up`, or remove a source that no longer ships the
  recipes from `[[recipe_sources]]`.
- A dotfiles repo with no remote fails its pull on every `ralph up`, so
  `ralph up` never removes its orphans. `ralph clean` does not sync and
  removes them.
- A disabled recipe, or a single item filtered by host or profile, is not
  frozen. Its artifacts become orphans and cleanup removes them.
- Explicit `[[recipes]]` refs need no freeze: a missing on-host recipe file
  fails config loading.
