# ADR-0008: One run lock serializes up, apply, sync and clean, and a second run fails at once

**Date:** 2026-12-06
**Status:** Accepted

**Scope:** `internal/lockfile`, `cmd/ralph/commands` (`acquireRunLock` in `sequence.go`, `cmd_sync.go`, `cmd_clean.go`). Recorded from the code on 2026-12-06; the decision is older.

## Context

ralph keeps two state files, `.builds_state` and `.recipe_state`. Each
is written atomically, but a run reads a file, changes it and writes it
back. Two runs at the same time both read the same baseline, and the
last writer silently drops the other's updates.

#22 added an advisory `flock(2)` on `.lock` in the state directory, held
for the whole of `up`, `apply` and `clean`. #76 made `sync` take it too,
because sync pulls the same checkouts `up` does. #76 also gave dry runs
`AcquireExisting`, which never creates the lock file.

The package comment from #22 names one alternative, waiting for the
lock, and turns it down. Overlapping runs are operator error, such as a
cron or loop run crossing an interactive one. They are not a queue.
Other alternatives were not recorded.

## Decision

- `up`, `apply`, `sync` and `clean` take the run lock first and hold it
  until the run ends (`acquireRunLock`).
- The lock is an exclusive, non-blocking `flock` on `<state dir>/.lock`.
  A second run fails at once with `ErrLocked`. It never waits.
- A real run creates the lock file when it is missing and writes its
  PID into it. The PID is a hint for a person. The `flock` alone decides
  who holds the lock.
- A dry run takes the lock with `lockfile.AcquireExisting`. It opens the
  file read-only and never creates it or its directory. With no lock
  file, no run can hold the lock, so the dry run goes on. While a real
  run holds the lock, the dry run fails like any other run.
- The lock file is never removed, because deleting it would race other
  runs that are taking the lock.

## Consequences

- Two runs never interleave their state writes.
- A run that starts while another one runs exits at once. A cron or loop
  job that overlaps an interactive run fails and must be run again.
- The kernel drops the lock when the process dies, so a crashed run
  never blocks the next one.
- A dry run never shows state that a real run is halfway through
  writing.
- Other commands (`doctor`, `list`, `outdated` and the rest) take no
  lock.
