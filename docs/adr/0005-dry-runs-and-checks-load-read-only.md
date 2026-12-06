# ADR-0005: A dry run or a check loads the config read-only, so no recipe source is cloned or moved

**Date:** 2026-12-06
**Status:** Accepted

**Scope:** `internal/config` (`LoadOptions.ReadOnly`, `readOnlySourceCheckout`, `validateLoaded`), `cmd/ralph/commands` (`loadRunConfig`, `cmd_doctor.go`, `cmd_enable.go`, the commands that only read). Recorded from the code on 2026-12-06; the decision is older.

## Context

Loading the config resolves each `[[recipe_sources]]` entry to a checkout
in the sources directory. A normal load clones a source that has no
checkout yet, and moves a checkout to its pinned `ref`, fetching when the
ref is not known locally.

Before #79, every load did this, a dry run and `ralph doctor` included.
`--dry-run` promises to show changes without making them, and a check
should write nothing. #79 gave dry runs and doctor a read-only load. #83
moved the commands that only read onto it too.

The alternatives were not recorded.

## Decision

- A dry run of `up`, `apply`, `sync` and `clean` (`loadRunConfig`) and
  `ralph doctor` load with `config.LoadOptions{ReadOnly: true}`. So do the
  commands that only read: `list`, `list recipes`, `graph`, `outdated`,
  `add`, and `migrate` under `--status` or `--dry-run`.
- A read-only load never clones, fetches or checks out a source
  (`readOnlySourceCheckout`).
  - A source that is not cloned loads no recipes and goes in
    `cfg.MissingRecipeDirs`, so cleanup freezes the recipes it recorded
    (ADR-0003).
  - A checkout off its pin loads the recipes it has.
  - Each case warns on stderr that the preview may be incomplete.
- With a source left unloaded, a `depends_on` entry that names no build or
  package is a warning, not an error (`validateLoaded`). A normal load
  still fails on it.
- `enable`, `disable` and a real `migrate` keep the normal load, even with
  `--dry-run`. They need the source at its pin. They look the recipe up in
  the source's checkout (`verifySourceRecipeExists`). They read the
  source's `overrides.toml`, which can target local recipes too, and the
  legacy paths in source recipes.

## Consequences

- A dry run or doctor can show less than a real run does: an uncloned
  source's recipes are missing, and a checkout off its pin shows the
  recipes it has. The warnings say so, and the next real `ralph up` catches
  up.
- On a read-only load with a source unloaded, a misspelled `depends_on`
  name is only a warning.
- `ralph enable --dry-run` and `ralph disable --dry-run` can still clone a
  source or move it to its `ref`.
