# ralph architecture

## Overview

ralph is one Go binary that reads a TOML config and changes the machine to
match it. `ralph up` syncs git checkouts, runs an ordered list of phases, and
records what it made. It runs on demand and talks to git, the shell and the
commands the config names. The file-by-file map and the invariants are in
[CLAUDE.md](CLAUDE.md), and the reasons behind them in [docs/adr/](docs/adr/).

## Structure

| Path | Owns |
|---|---|
| `cmd/ralph/commands/` | The cobra commands, the sync sequence and all output |
| `internal/config/` | Loading, merging and checking the config, recipes and recipe sources |
| `internal/apply/` | The ordered phase list; each phase has a run step and a declare step |
| `internal/dotfile/`, `internal/shell/`, `internal/repo/`, `internal/hooks/`, `internal/packages/` | The work of each kind of item |
| `internal/cleanup/`, `internal/state/` | The manifest of what recipes own, and safe removal |
| `internal/execx/`, `internal/gitutil/` | Running commands with timeouts, and git |
| `internal/report/` | The run report, as text and JSON |
| `internal/agentdoc/`, `embed.go`, `facts.go` | The operating doc behind `ralph docs` |
| `upgradenotes/` | Public Go package for upgrade note files |

## Data flow

A `ralph up` runs in this order:

1. Take the run lock, or fail when another run holds it
   ([docs/adr/0008](docs/adr/0008-one-run-lock-and-a-second-run-fails-at-once.md)).
2. Load `config.toml`, merge the overlay, clone or move recipe sources to their
   `ref`, and merge the recipes.
3. Sync: pull the dotfiles repo, the recipe sources and the package clones.
   Reload the config when a pull moved the dotfiles repo or a source.
4. Apply: run each phase and add a step per item to the report. Builds and
   packages run in one phase, sorted by `wave` and `depends_on`.
5. Clean up when asked: compare the manifest this config would produce with the
   recorded one, and remove what is left over.
6. Save the new manifest and print the report.

Steps 4 and 5 read the same phase list, so a phase cannot create a file that
cleanup does not know about
([docs/adr/0006](docs/adr/0006-one-phase-list-drives-apply-and-the-manifest.md)).
`--dry-run` takes the same path and writes nothing
([docs/adr/0005](docs/adr/0005-dry-runs-and-checks-load-read-only.md)).

## Storage

Everything is in the state directory, `~/.config/ralph` by default:

- `.recipe_state` and `.builds_state`: JSON, written to a temp file and renamed.
- `.lock`: the run lock.
- `generated/`: the shell files the rc file sources.
- `pkg/` and `sources/`: git clones of packages and recipe sources.

Outside it, ralph writes the targets the config names, one marked block in the
shell's rc file, and backups next to files it replaces.
[docs/configuration.md](docs/configuration.md#state-files) describes the state
files.

## Interfaces

- **CLI.** [docs/commands.md](docs/commands.md) lists every command, flag and
  exit code.
- **JSON.** `-o json` on the commands that support it. The report shape is a
  contract.
- **`version -o json`.** Four fixed keys. ralph also asks the tools it installs
  for the same object
  ([docs/adr/0009](docs/adr/0009-version-o-json-is-one-fixed-four-key-object.md)).
- **Recipe sources.** A git repo with `recipe.toml` files, and optionally an
  `overrides.toml` and upgrade notes.
- **Go package.** `github.com/mad01/ralph/upgradenotes`, for other modules that
  keep upgrade notes.
