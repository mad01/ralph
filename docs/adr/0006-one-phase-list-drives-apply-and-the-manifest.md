# ADR-0006: One phase list drives both the apply run and the intended manifest

**Date:** 2026-12-06
**Status:** Accepted

**Scope:** `internal/apply` (`phases`, `Run`, `IntendedManifest`, the phase files, `guard_test.go`). Recorded from the code on 2026-12-06; the decision is older.

## Context

Cleanup diffs the manifest the last run recorded against the intended
manifest: the artifacts the active config would produce (ADR-0001). A path
a run creates that the intended manifest leaves out is never recorded, so
cleanup can never remove it.

Before #82, the intended manifest came from its own function in the cobra
layer (`buildIntendedManifest` in `cmd/ralph/commands/cleanup.go`). It
walked the config items apart from the phase functions that create the
artifacts. #82 moved the apply sequence into `internal/apply` with one
phase list, so the manifest cannot miss an artifact a phase creates.

The alternatives were not recorded.

## Decision

- `phases` in `internal/apply/apply.go` is the apply sequence in order.
  Each entry has a run step, and a declare step when the phase leaves
  tracked artifacts.
- `apply.Run` calls every run step. `apply.IntendedManifest` walks the
  same list and calls every declare step. There is no second list.
- Per item type, the run and declare steps share the helper that derives
  the artifact (its expanded path and state kind), in the same phase file:
  for example `mirrorEntries` and `dotfileKind`.
- `guard_test.go` runs a real apply over a fixture with every disk-writing
  phase. It fails when a created path is missing from the manifest, or a
  declared path was not created.

## Consequences

- A new item type is one entry in `phases`, which wires it into
  `ralph up`, `ralph apply` and the intended manifest.
- A phase that writes to disk needs a declare step, and an item in the
  guard fixture. The guard catches only what the fixture exercises.
- Phases that leave no tracked artifact (hooks, tool checks) have no
  declare step.
