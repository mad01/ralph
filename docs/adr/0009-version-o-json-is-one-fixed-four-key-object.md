# ADR-0009: `version -o json` reports a build as one fixed four-key object that other tools share

**Date:** 2026-12-06
**Status:** Accepted

**Scope:** `internal/buildinfo`, `internal/binversion`, `cmd/ralph/commands/cmd_version.go`, and the doctor checks that probe installed binaries (`cmd/ralph/commands/cmd_doctor.go`). Recorded from the code on 2026-12-06; the decision is older.

## Context

ralph builds and installs other tools, and `ralph doctor` reports which
build of each installed binary is on disk. The commit that added
`internal/binversion` (2026-05-28) set up a convention: a `version`
subcommand that, under `-o json`, prints `{"version": "<sha>"}`.
`ralph version -o json` printed that shape, so that other tools could
adopt it and one probe would work for all of them.

#33 widened the object to four keys, added `internal/buildinfo`, and let
doctor date an installed binary against its source by the commit it
reports.

The alternatives were not recorded.

## Decision

- A tool that follows the convention has a `version` subcommand. With
  `-o json` it prints one JSON object with the keys `version`, `commit`,
  `tag` and `build_time`.
- All four keys are always present. A value the build could not
  determine is the empty string, so a reader parses one fixed shape.
- `version` is the short commit for a local or fleet build and the
  release version, with no leading `v`, for a release build. `commit` is the full commit,
  `tag` the last release tag, and `build_time` the build time in UTC
  RFC3339.
- The key names are frozen. `buildinfo.Info` holds them, and ralph uses
  that one type both to print its own build and to read another tool's.
- A probe (`binversion.Probe`) accepts what older tools print: `version`
  alone, with the other fields empty. It ignores unknown keys. A missing
  binary, a non-zero exit, a timeout (after one retry), output that is not
  JSON or an empty `version` makes the build unknown. The caller treats an unknown build
  as unknown, never as an error.
- Doctor probes a binary only when its item sets `version_check`,
  because an arbitrary binary may treat `version -o json` as a command
  that changes something.

## Consequences

- One probe works for ralph and for every tool that follows the
  convention.
- A key cannot be renamed or dropped without breaking the tools that
  read it.
- A tool that predates the four keys still probes, but doctor can date
  it only by `version`, which works when that is a short commit.
