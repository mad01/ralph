# ADR-0004: A corrupt state file is moved aside, and the run starts from an empty state

**Date:** 2026-12-06
**Status:** Accepted

**Scope:** `internal/state` (`ErrCorrupt`, `corrupt.go`), `internal/cleanup/cleanup.go` (`loadPreviousState`), `cmd/ralph/commands` (`cmd_clean.go`, `cmd_state.go`, `doctor_state.go`). Recorded from the code on 2026-12-06; the decision is older.

## Context

`.recipe_state` is the baseline cleanup diffs against. Before #78, any
error loading it made the run warn and skip both the diff and the save.
A file that did not parse was never replaced, so every later run skipped
the same way.

A file can also fail to read (permissions, I/O). Such a file may still
hold a good manifest.

The alternatives were not recorded.

## Decision

- `state.Load` wraps a parse failure in `state.ErrCorrupt`, so callers tell
  it apart from a read error.
- On `ralph up` and `ralph apply`, a corrupt file is moved to
  `.recipe_state.corrupt-<UTC time>`. A numeric suffix keeps an earlier
  backup from being overwritten. The run then goes on from an empty state.
- From an empty state nothing is an orphan, so that run removes nothing
  and records a fresh manifest.
- The repair is a warning on stderr and a `load` warn step in the Cleanup
  phase, with cleanup on or off, so `-o json` shows it.
- A dry run only reports where the file would move.
- A read error keeps the file and skips the save.
- `ralph clean` and `ralph state show` refuse a corrupt file, and
  `ralph doctor` fails its state check, until `ralph up` has replaced it.

## Consequences

- Cleanup forgets what the corrupt file recorded. Those artifacts stay on
  disk until the user removes them. The backup keeps the old content.
- A bad file no longer stops every later run from recording state. The
  next run diffs against the fresh manifest as usual.
