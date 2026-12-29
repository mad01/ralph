# Commands Reference

Ralph provides commands for managing dotfiles, shell configurations, packages, and system health checks.

## Global Flags

These flags are available on all commands:

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--dry-run` | `-n` | `false` | Show what changes would be made without applying them. Implies --verbose. |
| `--verbose` | `-v` | `false` | Show per-item detail in the summary. Without this flag, only phase count lines are printed. |
| `--quiet` | `-q` | `false` | Show only failures in the summary. |
| `--output` | `-o` | `text` | Output format: `text` (human-readable) or `json` (machine-readable). Only some commands support `json`; see [JSON output](#json-output). |

A dry run also leaves recipe sources as they are: it never clones a source that has no checkout yet, and never moves a checkout to a changed `ref`. A source that is not cloned loads no recipes, and one off its `ref` loads the recipes it has. Either way ralph prints a warning on stderr that the preview may be incomplete.

Commands that only read leave recipe sources as they are too, with or without `--dry-run`: `ralph list`, `ralph list recipes`, `ralph graph`, `ralph outdated`, `ralph add`, `ralph migrate --status` and `ralph doctor`. `ralph enable` and `ralph disable` are the exception. They clone a missing source and move it to its `ref` even with `--dry-run`, because they look the recipe up in the source's checkout and read the source's `overrides.toml`.

A source left unloaded this way may declare a build or package that a `depends_on` entry names. So when nothing declares it, the entry is a warning, not a validation error. A run that clones the source still fails on that entry if the source does not declare it either.

### JSON output

Pass `--output json` (`-o json`) to get machine-readable output on stdout.
Progress and log lines are suppressed in this mode, so stdout carries only the
JSON document and you can pipe it straight into `jq`.

These commands support `-o json`:

| Command | JSON document |
|---------|---------------|
| `up`, `clean`, `doctor`, and the deprecated `apply` | The run report described below. |
| `config` | The config state, see [`ralph config`](#ralph-config). |
| `version` | The build metadata object, see [`ralph version`](#ralph-version). |
| `state show` | The recipe-state manifest, see [`ralph state show`](#ralph-state-show). `--json` is an alias. |
| `outdated` | The per-package check results, see [`ralph outdated`](#ralph-outdated). `--json` is an alias. |
| `notes show` | The listed upgrade notes, see [`ralph notes show`](#ralph-notes-show). |

Every other command rejects `-o json`, the deprecated `sync` included. It exits
1 before doing any work, prints nothing on stdout, and names the command in a
one-line error on stderr:

```bash
ralph list -o json
# JSON output (-o json) is not supported for "ralph list"
```

The report-producing commands share one run report:

```bash
ralph up --no-sync -o json | jq '.summary'
# { "ok": 12, "warnings": 0, "failed": 0, "skipped": 1 }

ralph doctor -o json | jq -e '.summary.failed == 0'   # exit 0 when healthy
```

The document shape is:

```json
{
  "command": "up",
  "dry_run": false,
  "summary": { "ok": 0, "warnings": 0, "failed": 0, "skipped": 0 },
  "phases": [
    { "name": "Dotfiles", "steps": [
      { "name": "bashrc", "status": "ok", "message": "", "recipe": "" }
    ] }
  ],
  "exit_code": 0
}
```

`status` is one of `ok`, `warn`, `fail`, `skip`; `error` is added to a step only
when it failed. `exit_code` matches the process exit code (0 clean, 1 failures,
2 warnings-only). This is the contract the integration tests assert against.

Doctor steps for builds and packages carry a `build` object when the item's
installed binary answered the [`version -o json`](#ralph-version) probe. Fields
the binary did not report are left out, and a step whose binary was never
probed has no `build` key at all:

```bash
ralph doctor -o json | jq '.phases[] | select(.name == "Packages") | .steps[] | {name, build}'
# {
#   "name": "csl",
#   "build": {
#     "version": "2917e73",
#     "commit": "2917e735a634884fa21ff45a833e2067dc2236be",
#     "tag": "csl/v0.8.0",
#     "build_time": "2026-08-13T19:32:27Z"
#   }
# }
```

## `ralph up`

Pulls the dotfiles repo and recipe sources, syncs remote packages, and applies all configurations in one command. Replaces the separate `ralph sync` + `ralph apply` workflow.

### Execution Order

1. Legacy migration (automatic dotter-to-ralph config migration)
2. Dotfiles repo pull
3. Recipe sources pull (`update = true` sources only)
4. Remote package sync
5. Config reload (only when the pull moved the dotfiles repo or a recipe source)
6. Pre-apply hooks
7. Directories (create if missing)
8. Directory mirrors (symlink files or subdirectories from source to target)
9. Repositories (clone or pull)
10. Dotfiles (symlink, copy, or template)
11. Shell configuration (generate alias and function files, inject source lines into RC files)
12. Tool checks (verify installed, print hints for missing tools)
13. Builds + Packages (unified phase, topologically sorted by `depends_on`)
14. Post-apply hooks
15. Cleanup (if `--enable-cleanup` or `auto_cleanup` is set)
16. Print report summary

A pull or a changed `ref` can move a recipe source to another commit. ralph then shows the upgrade notes the move brought: the note files in the source's `docs/upgrade-notes/` that the old commit did not have. A new file counts whatever date the note carries, since a note can merge days after its date. One case is different. When the old commit had no note files at all, only notes dated on or after that commit's date count. That way a source that gains its notes folder does not show every older note at once. They print on stderr after the summary, and under `-o json` they go into the report's `upgrade_notes` field instead. ralph only shows a note's steps; it never runs them. `apply`, `sync` and `clean` show them too when they move a source, and a dry run moves nothing, so it shows none. `enable`, `disable` and `migrate` can also move a source to a changed pinned `ref` when they load the config, and they show no notes: run `ralph notes show --source <name>` to read what the source ships. If a run fails or is cut off after it moved a source, the next run does not show that source's notes again; `ralph notes show --source <name>` lists them.

Notes never fail a run or change its exit code. Two warnings can appear on stderr instead, also under `-o json`:

- `Warning: recipe source '<name>' moved, but its upgrade notes could not be read: <reason>`: ralph could not list the notes folder or read the old commit, for example in a shallow clone that lacks it. That source shows no notes.
- `Warning: recipe source '<name>' moved; skipped upgrade note files this ralph cannot read: <file> (<reason>)`: those files did not decode. The source's other notes still show. A key ralph does not know is ignored, so a note written for a newer ralph still shows.

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--no-sync` | `false` | Skip the sync steps (dotfiles repo pull, recipe sources pull, package sync) and only apply. Equivalent to the old `ralph apply`. |
| `--overwrite` | `false` | Overwrite existing files at symlink target locations. |
| `--skip` | `false` | Skip symlinking if the target file already exists. |
| `--force` | `false` | Force re-run of `once` builds and package rebuilds even if previously completed. |
| `--build=NAME` | `""` | Run only the named build hook. Also works with `manual` builds. |
| `--reset-builds` | `false` | Clear all build state before running, forcing every package and `once` build to rebuild. Not needed to recover a deleted binary — a missing `install_path` self-heals on a plain `ralph up` (see [packages › change detection](packages.md#change-detection)). |
| `--enable-cleanup` | `false` | After apply, remove orphaned artifacts owned by recipes that disappeared or are disabled. Honors per-recipe `delete_behavior`. Removes nothing when a sync step failed in the same run. See [recipes](recipes.md#recipe-deletion-and-cleanup). |

If neither `--overwrite` nor `--skip` is provided, existing files are backed up before being replaced. The backup is `<target>.bak.<timestamp>`, next to the target. One case leaves no backup: a symlink at a target that an earlier run recorded as a recipe's link. ralph made that link, so it holds nothing of yours, and it is replaced.

### Examples

```bash
# Full sync + apply
ralph up

# Preview changes without modifying anything
ralph up --dry-run

# Apply only (skip the sync steps)
ralph up --no-sync

# Overwrite existing files instead of backing them up
ralph up --overwrite

# Re-run a build that was previously completed
ralph up --force

# Run a specific manual build
ralph up --build=my-tool

# Reset all build state and apply
ralph up --reset-builds

# Sync, apply, and prune orphans from removed/disabled recipes
ralph up --enable-cleanup
```

## Uninstalling a recipe

There is no dedicated uninstall command. Uninstalling is declarative: disable
the recipe, then let `ralph up` reconcile the difference and prune the orphaned
artifacts.

```bash
# 1. Disable the recipe (writes enable = false to config.toml)
ralph disable my-recipe

# 2. Reconcile: up removes artifacts no longer owned by an enabled recipe
ralph up --enable-cleanup
```

If the recipe defined `pre_uninstall` / `post_uninstall` hooks, they run during
this cleanup (before and after artifact removal) to tear down external state
ralph doesn't track — see [`[hooks.pre_uninstall]`](configuration.md#hookspre_uninstall-and-hookspost_uninstall).

The cleanup phase compares the artifact manifest from the previous run against
the set of artifacts the now-reduced config intends to manage. Anything the
disabled recipe used to own — symlinks, copies, directories, and shell
aliases/functions/env vars — becomes an orphan and is removed through the same
safe-delete rails the cleanup phase always uses (HOME-prefixed paths only, no
globs, kind-checked). Preview it first with `--dry-run`:

```bash
ralph up --enable-cleanup --dry-run
```

A plain `ralph up` between the two steps does not lose the recipe: the manifest
keeps it as pending removal until a cleanup runs.

To remove the recipe permanently, delete its directory from the dotfiles repo
(or its `[[recipes]]` reference) and run `ralph up --enable-cleanup` — the same
reconcile removes its artifacts. Set `auto_cleanup = true` under
`[recipes_config]` to make every `ralph up` reconcile without the flag.

## `ralph add`

Scaffolds a new recipe directory with a template `recipe.toml` under `<dotfiles_repo_path>/recipes/<name>/`.

Recipe names must be alphanumeric with hyphens only (no leading hyphen). Errors if the recipe directory already exists.

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--description` | `""` | Set the recipe description in the generated `recipe.toml`. |

Honors the global `--dry-run` flag.

### Examples

```bash
# Create a new recipe scaffold
ralph add my-tool

# Create with a description
ralph add my-tool --description "My custom tool setup"

# Preview without creating files
ralph add my-tool --dry-run
```

## `ralph enable` / `ralph disable`

Toggle a recipe override in config.toml. Sets `enable = true` or `enable = false` in `[recipes_config.overrides.<name>]`.

These commands only change the config override -- they do not install or remove artifacts. Use `ralph up` after enabling to apply, or `ralph up --enable-cleanup` after disabling to also remove the recipe's artifacts.

### Flags

No additional flags. The global `--dry-run` (`-n`) prints what the command would
change in config.toml and leaves config.toml as it is. It still clones a recipe
source that is not cloned yet, and moves one to its `ref`; see
[Global Flags](#global-flags).

### Examples

```bash
# Enable a recipe
ralph enable my-recipe

# Preview the config.toml change without writing it
ralph disable my-recipe --dry-run

# Disable a recipe (config only, no cleanup)
ralph disable my-recipe

# Disable and remove its artifacts
ralph disable my-recipe && ralph up --enable-cleanup
```

## `ralph apply` (deprecated)

> **Deprecated:** Use `ralph up --no-sync` instead.

Applies all configurations defined in your config file. It runs the same apply sequence as `ralph up`, without the sync steps: it never pulls the dotfiles repo, recipe sources, or packages.

### Execution Order

1. Legacy migration (automatic dotter-to-ralph config migration)
2. Pre-apply hooks
3. Directories (create if missing)
4. Directory mirrors (symlink files or subdirectories from source to target)
5. Repositories (clone or pull)
6. Dotfiles (symlink, copy, or template)
7. Shell configuration (generate alias and function files, inject source lines into RC files)
8. Tool checks (verify installed, print hints for missing tools)
9. Builds + Packages (unified phase, topologically sorted by `depends_on`)
10. Post-apply hooks
11. Cleanup (if `--enable-cleanup` or `auto_cleanup` is set)
12. Print report summary

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--overwrite` | `false` | Overwrite existing files at symlink target locations. |
| `--skip` | `false` | Skip symlinking if the target file already exists. |
| `--force` | `false` | Force re-run of `once` builds and package rebuilds even if previously completed. |
| `--build=NAME` | `""` | Run only the named build hook. Also works with `manual` builds. |
| `--reset-builds` | `false` | Clear all build state before running, forcing every package and `once` build to rebuild. Not needed to recover a deleted binary — a missing `install_path` self-heals on a plain `ralph up` (see [packages › change detection](packages.md#change-detection)). |
| `--enable-cleanup` | `false` | After apply, remove orphaned artifacts owned by recipes that disappeared or are disabled. Honors per-recipe `delete_behavior`. See [recipes](recipes.md#recipe-deletion-and-cleanup). |

If neither `--overwrite` nor `--skip` is provided, existing files are backed up before being replaced. The backup is `<target>.bak.<timestamp>`, next to the target. One case leaves no backup: a symlink at a target that an earlier run recorded as a recipe's link. ralph made that link, so it holds nothing of yours, and it is replaced.

### Examples

```bash
# Standard apply
ralph apply

# Preview changes without modifying anything
ralph apply --dry-run

# Overwrite existing files instead of backing them up
ralph apply --overwrite

# Re-run a build that was previously completed
ralph apply --force

# Run a specific manual build
ralph apply --build=my-tool

# Reset all build state and apply
ralph apply --reset-builds

# Apply and prune orphans from recipes that were removed or disabled
ralph apply --enable-cleanup
```

## `ralph clean`

Removes artifacts owned by recipes that are gone from your config or disabled. Compares the recorded recipe manifest (`.recipe_state` in the [state directory](configuration.md#state-directory)) against the manifest the current config would produce, then removes the difference through the safe-delete rails.

Use `ralph up --enable-cleanup` to run cleanup as part of an apply. Use `ralph clean` to run it standalone — for example, when you have already applied and only want to prune.

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--recipe=NAME` | `""` | Clean only the named recipe. The recipe must have entries in the previous manifest. Only that recipe's entry in the manifest is updated; other recipes' entries are left untouched. |

Honors the global `--dry-run` flag.

### Safety rails

Every removal goes through `SafeRemove`, which rejects:

- Paths containing glob characters (`*`, `?`, `[`, `]`, `{`, `}`)
- Paths outside `$HOME`
- `install_paths` still declared by an active package or build in the current manifest — never removed, even if the recipe that previously owned them is now an orphan (cross-recipe guard)
- The currently-running `ralph` binary, or a symlink pointing to it — cleanup never deletes itself mid-run
- Symlinks that are no longer symlinks (replaced by a regular file)
- Directories that are not empty
- Repos — always abandoned in v1, never auto-removed

Recipes flagged `delete_behavior = "abandon"` are logged but never have their artifacts removed.

When a recipes directory that ralph scans is missing, ralph keeps the recipes the manifest recorded from it and prints a warning that names the directory. See [recipes](recipes.md#how-it-works).

### Examples

```bash
# Preview what cleanup would remove
ralph clean --dry-run

# Clean orphans across all recipes
ralph clean

# Test removal of a specific recipe without persisting state
ralph clean --recipe themes --dry-run
```

## `ralph state`

Inspects ralph's per-recipe artifact manifest, `.recipe_state` in the [state directory](configuration.md#state-directory) (`~/.config/ralph/.recipe_state` by default).

### `ralph state show`

Prints the manifest. By default, formats as a human-readable list grouped by recipe and artifact kind. A recipe marked `pending removal` is gone from the config; the next cleanup removes its artifacts.

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--json` | `false` | Output the raw manifest as indented JSON. Alias for the global `-o json`; both print the same document. |

### Examples

```bash
# Print the manifest
ralph state show

# Pipe the JSON form into jq
ralph state show -o json | jq '.recipes.brain'
```

## `ralph init`

Interactively creates a new ralph configuration file. Prompts for the path to your dotfiles repository and writes a starter config to the default location. When the repository directory exists, it also adds `config.local.toml` to the repository's `.gitignore`.

If a config file already exists, you are asked whether to overwrite it.

### Flags

No additional flags. With the global `--dry-run` (`-n`), init still asks its questions, then prints the config it would write and writes nothing.

### Examples

```bash
ralph init

# Preview the starter config without writing it
ralph init --dry-run
```

## `ralph list`

Displays all items managed by ralph along with their current status.

Shows:
- Dotfiles and their symlink status (correctly linked, broken, not linked)
- Packages with update status, source type, and last build time
- Tools and their install status
- Shell aliases and their commands
- Shell functions

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--source` | `""` | Filter packages by source type: `"local"`, `"remote"`, `"make"`, or `"go-install"`. |

### Examples

```bash
# List everything
ralph list

# Show only remote packages
ralph list --source remote
```

### `ralph list recipes`

Shows all discovered recipes with their enabled/disabled status and a summary of item counts (dotfiles, aliases, functions, builds, packages, etc.).

```bash
# List all recipes and their status
ralph list recipes
```

## `ralph config`

Shows the merged user-editable config: the main config file with the `config.local.toml` overlay applied, before recipes are merged in. The header names the resolved config path, its load status (`loaded`, `missing`, or `parse error`), whether a local overlay is present, and the recipe sources cache directory; the body is the merged config as TOML. Unset directory defaults (`packages_dir`, `recipes_config.dir`) print as the values ralph actually uses, not empty strings.

`--effective` shows the fully resolved config instead: recipes merged in, host and profile gates applied — the config every other ralph command runs on. On a machine fed by `[[recipe_sources]]` the two differ substantially: the user files stay small while the effective config carries every recipe item. The effective output ends with the loaded-recipe list (with waves) and the host-filtered recipes whose artifacts ralph freezes rather than cleans up, printed as TOML comments so the body stays one parseable document.

`ralph config --help` carries the editing reference: the config resolution order (`$RALPH_CONFIG`, then `$XDG_CONFIG_HOME/ralph/config.toml`, then `~/.config/ralph/config.toml`), the overlay merge semantics, and an annotated example covering every top-level key. The full key-by-key reference stays in [configuration.md](configuration.md).

A missing or unparseable config file prints the header with the failure status and exits 1.

Pair it with doctor: doctor shows the state ralph resolved, config shows which file and key to change.

### Flags

- `--effective` — resolve recipes, host gates, and profile gates before printing.

`-o json` wraps the same data in one object: `config_file`, `status`, `local_overlay`, `local_present`, `effective`, and `config`, plus `loaded_recipes` and `host_filtered_recipes` in effective mode.

### Examples

```bash
# Where is my config, and what does it currently say?
ralph config

# What is ralph actually running on, recipes included?
ralph config --effective

# The annotated reference for editing
ralph config --help

# Machine-readable
ralph config -o json | jq '.config.profiles'

# Which recipes contributed, in wave order?
ralph config --effective -o json | jq '.loaded_recipes'
```

## `ralph profile`

Reads and writes this machine's profiles. Profiles gate which recipes apply: a recipe with `profiles = [...]` runs only when its profiles intersect this machine's. A machine with no profiles runs only the recipes that set no `profiles`. See [machine profiles](configuration.md#machine-profiles).

The profiles live in the git-ignored `config.local.toml` overlay next to your `config.toml`.

### `ralph profile show`

Prints this machine's profiles on one line. When none are set, it says so and names the overlay path.

### `ralph profile set`

Writes the given profiles to `config.local.toml` and creates the file if it is missing. It keeps the other keys in the file but drops its comments. Separate profiles with spaces or commas. With no arguments, it prompts for the list (default `personal`).

### Flags

No additional flags. With the global `--dry-run` (`-n`), `profile set` prints the file it would write and writes nothing.

### Examples

```bash
# Show this machine's profiles
ralph profile show

# Set one profile
ralph profile set personal

# Set two profiles
ralph profile set personal work

# Preview the overlay without writing it
ralph profile set work --dry-run
```

## `ralph doctor`

Performs health checks across your entire ralph setup and reports any issues found.

Checks performed:
- Configuration file readability and validity. A `depends_on` cycle fails config loading, and so does a `depends_on` entry that names a missing build or package. Doctor reports either as the `config` failure, with the cycle or the missing name.
- git on PATH: a failure when git is missing and the config needs it (the dotfiles repo, active repos, remote or make packages, recipe sources). No line when nothing needs git.
- State files: `.recipe_state` and `.builds_state` in the state directory. A missing file is fine (fresh install). A file that does not parse fails, and so does a `.recipe_state` with a schema version newer than this ralph knows. The next `ralph up` moves a `.recipe_state` that does not parse aside to `.recipe_state.corrupt-<UTC time>` and records a fresh one (cleanup then forgets what the old one recorded); a `.recipe_state` it cannot read stays as it is. `ralph up --reset-builds` deletes an unreadable `.builds_state`.
- Recipe sources: each active `[[recipe_sources]]` checkout must be a git checkout. If it isn't, doctor warns, since `ralph up` can't update it. A recipes directory that discovery found missing, local or in a source, is a warning naming the path. Doctor loads the config without changing any source. A source that isn't cloned yet is a warning, and its recipes aren't checked. A checkout whose HEAD isn't at its `ref` is a warning too. `ralph up` clones or moves them.
- Dotfile symlinks (broken links, wrong targets, non-symlink files)
- Directories (existence, correct type)
- Dangling links: leftover symlinks no recipe declares (see below)
- Repositories (cloned, valid git repo)
- Build state (completed, pending, working directory existence). A build with a `verify` command is checked by running it instead — exit 0 reports OK, non-zero reports drift as a warning. See [verify commands](configuration.md#verify-commands).
- Packages (cloned, build state, working directory existence)
- Tools (installed or missing)
- RC files (ralph managed block present, sourced files exist)

The text output groups items by owner. An item a recipe owns appears under the recipe's name. An item no recipe owns (declared straight in `config.toml`, or one of ralph's own checks such as the state files) appears under the name of the check, for example `Dotfiles` or `State`.

Items gated to other hosts via `hosts` are skipped (reported as `other host` under `--all`), matching what `ralph up` would actually apply on this machine — so a host-specific symlink does not false-positive elsewhere.

The dangling-links check reads the directories recipes link into: every `dirs_mirror` target, every `directories` target, and the parent directory of every dotfile target. Unlike the other checks it ignores an item's own `hosts`, `profiles`, and `enable` filters, so links left by a disabled item are found too. It looks at the direct children of each directory and warns about every symlink whose destination no longer exists and points into the dotfiles repo or the recipe sources cache (`~/.config/ralph/sources`). Such a link is left over from a dotfile or mirrored entry that was renamed or removed. `ralph clean` can't remove it when the `.recipe_state` manifest does not track it, for example when the link predates the manifest. Links pointing anywhere else belong to other tools and are not reported. A dotfile that applies on this machine and has a missing source is reported by the dotfile check instead. Doctor only reports these links; remove them by hand.

Builds and packages that declare both `install_paths` and
`version_check = true` are probed with [`version -o json`](#ralph-version), and
the build they report is appended to their line:

```
OK  csl: last built at 2026-08-13 19:00:00 (installed 2917e735, tag csl/v0.8.0, built 2026-08-13T19:32Z)
```

Parts the binary did not report are left out. Package checks use a SHA-shaped
`commit`, or a legacy 7-40 character hexadecimal `version`, to compare the
installed binary with repository HEAD. For packages, Doctor also checks the
recorded `install_paths` content hash, so its result agrees with `ralph up`.
Probing is opt-in because arbitrary binaries may interpret `version` as a
mutating command.

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--all` | `false` | Show all items, not just problems. Equivalent to `--verbose` for doctor output. |

### Exit codes

| Code | Meaning |
|------|---------|
| 0 | Every check passed. |
| 1 | One or more checks failed, or the config could not be loaded. |
| 2 | Warnings only, no failures. |

### Examples

```bash
# Run all health checks
ralph doctor

# Show all items including healthy ones
ralph doctor --all

# --verbose also shows all items
ralph doctor --verbose
```

## `ralph sync` (deprecated)

> **Deprecated:** Use `ralph up` instead, which syncs and applies in one step.

Runs the sync steps of `ralph up` and nothing else: pulls the dotfiles repository, pulls `update = true` recipe sources, and clones or pulls remote packages. Package results land in one "Packages (sync)" report phase. Does not build or install anything -- use `ralph up` instead, which handles both syncing and building. Holds the same run lock as `ralph up`, so it exits at once while another run is in progress.

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--package=NAME` | `""` | Sync only the named package. |
| `--no-pull` | `false` | Skip pulling the dotfiles repo and recipe sources before syncing packages. |

### Examples

```bash
# Sync everything (pull dotfiles, recipe sources, remote packages)
ralph sync

# Sync a single package
ralph sync --package neovim

# Sync packages only, without pulling the dotfiles repo or recipe sources
ralph sync --no-pull

# Preview what would change
ralph sync --dry-run

# The replacement: sync and apply in one step
ralph up
```

## `ralph outdated`

Checks for newer versions of managed packages. Compares the current state against the latest available version for each package.

How each source type is checked:

- **go-install**: Queries `go list -m -json <module>@latest` and compares against the configured `version`.
- **remote**, **make**: Queries `git ls-remote <repo> HEAD` and compares it with the HEAD of the local clone.
- **local**: Skipped (no remote to check).

Output is a colorized table by default.

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--json` | `false` | Output results as JSON for machine consumption. Alias for the global `-o json`; both print the same document. |

### Exit codes

| Code | Meaning |
|------|---------|
| 0 | All packages are up to date. |
| 1 | One or more packages have updates available. |
| 2 | Errors occurred during checks. |

### Examples

```bash
# Check all packages for updates
ralph outdated

# Machine-readable output
ralph outdated -o json

# Check, then update when something is outdated
ralph outdated || ralph up
```

`ralph outdated` exits non-zero when a package is outdated or a check failed, so chain `ralph up` with `||`, not `&&`. `ralph up` installs the configured `version` of a go-install package, so bump `version` first when one is outdated.

## `ralph migrate`

Updates broken symlinks after reorganizing your dotfiles repository structure. Uses `legacy_paths` mappings defined in recipe files to find and fix symlinks that point to old locations.

For this command to work, your recipes must define legacy path mappings:

```toml
[recipe.legacy_paths]
"old/path/file.txt" = "new/path/file.txt"
```

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--status` | `false` | Show migration status per recipe without making changes. Reports which legacy_paths blocks still have on-disk paths vs. which can be safely removed. |

### Examples

```bash
# Preview what symlinks would be updated
ralph migrate --dry-run

# Apply symlink migrations
ralph migrate

# Check migration status
ralph migrate --status
```

See [configuration](configuration.md) for details on the recipe file format and `legacy_paths`.

## `ralph graph`

Renders the recipe dependency graph as horizontal wave layers, showing which recipes run in each wave and a summary of their builds and packages.

### Flags

No additional flags.

### Examples

```bash
ralph graph
```

## `ralph docs`

Prints the operating doc built into the binary: how ralph runs, where its config and state live, the known failure modes and the first moves when something is off. It is [operating.md](../operating.md) with this build's default paths filled in. It reads no config, so it works when the config is broken.

### Flags

No additional flags.

### Examples

```bash
ralph docs
```

## `ralph install-skills`

Installs ralph's bundled Claude Code skills into `~/.claude/skills/`. Skills help Claude understand how to work with ralph configurations, recipes, and troubleshooting.

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--force` | `false` | Overwrite existing skill symlinks or directories. |

### Examples

```bash
# Install skills
ralph install-skills

# Overwrite any existing skill files
ralph install-skills --force

# Preview without installing
ralph install-skills --dry-run
```

## `ralph notes`

Works with upgrade notes. An upgrade note is one YAML file per change that tells a user what to run after an update. The file holds the date, the components the change touches, the first release of each component that carries it (`since`), a title, and the `change`, `run` and `verify` text. The folder can also hold `_header.md` and `_legacy.md`, the hand-written parts of the upgrade page; both are optional.

Every subcommand takes `--dir`, the folder that holds the note files. It defaults to `docs/upgrade-notes`, relative to the working directory.

### `ralph notes check`

Loads every note file and checks it against the note form. Prints each problem on its own line as `<file>: <problem>` and exits 1 when there is one. A file that does not parse is named in the error and exits 1 too. With no problem it prints one line that counts the notes.

| Flag | Default | Description |
|------|---------|-------------|
| `--dir` | `docs/upgrade-notes` | Folder that holds the note files. |
| `--components` | `""` | Component names that can be released, comma-separated. A `since` item that names another component is a problem. Empty accepts any name. |

### `ralph notes show`

Lists upgrade notes, newest first, with the Change, Run and Verify text of each indented under its label, ready to copy.

With `--component` it lists the notes of that component whose release is after `--from` and up to `--to`. A note no release carries yet (`<component> unreleased` or `main only`) counts only when `--to` is not set. Without `--component` it lists every note; `--from` or `--to` without `--component` is an error.

`--source` reads the `docs/upgrade-notes` folder in the checkout of a configured recipe source, in the `sources/` folder of the [state directory](configuration.md#state-directory). It loads the config read-only, so it never clones, fetches or moves the source. An unknown source, a source that is not cloned, or a checkout with no notes folder is an error. `--dir` and `--source` together is an error.

`-o json` prints `{"notes": [...]}`, one object per note with `id`, `date`, `components`, `since`, `title`, `change`, `run` and `verify`.

| Flag | Default | Description |
|------|---------|-------------|
| `--dir` | `docs/upgrade-notes` | Folder that holds the note files. |
| `--source` | `""` | Read the notes of this configured recipe source instead of `--dir`. |
| `--component` | `""` | List only the notes of this component. |
| `--from` | `""` | With `--component`, list notes released after this version (`X.Y.Z` or `vX.Y.Z`). |
| `--to` | `""` | With `--component`, list notes released up to this version. |

### `ralph notes generate`

Builds the upgrade page from the note files, `_header.md` and `_legacy.md`, and writes it to `--out`. When a note departs from the note form it prints the problems, writes nothing and exits 1. A page that is already up to date is left as it is. Honors the global `--dry-run` flag.

| Flag | Default | Description |
|------|---------|-------------|
| `--dir` | `docs/upgrade-notes` | Folder that holds the note files and the page parts. |
| `--out` | `docs/UPGRADING.md` | File to write the page to. |
| `--check` | `false` | Write nothing. Exit 1 with one line on stderr when the file on disk differs from the page the notes give. |

### `ralph notes fill`

`ralph notes fill <component> <version>` replaces the `since` item `<component> unreleased` with `<component> <version>` in every note file and keeps every other byte as it was. The version is `X.Y.Z`, with or without a leading `v`. It writes back only the files that change and prints each one, then a summary line. It skips a note file that is a symlink, so it never writes outside `--dir`. When it cannot fill a file, the error names that file and the command writes none. Honors the global `--dry-run` flag.

| Flag | Default | Description |
|------|---------|-------------|
| `--dir` | `docs/upgrade-notes` | Folder that holds the note files. |

### Examples

```bash
# Check the notes, allowing only these components in since items
ralph notes check --components belt,harvest,ralph

# What to run after moving belt from 2.28.0 to 2.29.0
ralph notes show --component belt --from 2.28.0 --to 2.29.0

# The notes a recipe source ships, as JSON
ralph notes show --source thismoon -o json | jq -r '.notes[].title'

# At release: write docs/UPGRADING.md, then check that it matches the notes.
# This is a release step: a pull request with a change does not regenerate
# the page.
ralph notes generate
ralph notes generate --check

# Mark the notes of a release
ralph notes fill belt v2.29.0
```

## `ralph version`

Prints the ralph version string: the short git commit for a local or fleet
build, the release version (`0.5.0`, no leading `v`) for a release build. Build metadata is embedded
at build time via `-ldflags`. A binary built without them (a plain `go build`,
or `go install github.com/mad01/ralph/cmd/ralph@main`) falls back to the commit
and timestamp the Go toolchain stamps into every binary.

With `-o json` it prints the full build metadata object:

```json
{
  "version": "2917e73",
  "commit": "2917e735a634884fa21ff45a833e2067dc2236be",
  "tag": "v0.1.0",
  "build_time": "2026-08-13T19:32:27Z"
}
```

| Field | Contents |
|---|---|
| `version` | Short commit for local and fleet builds, release version with no leading `v` for release builds |
| `commit` | Full 40-character commit the binary was built from |
| `tag` | Last release tag reachable from that commit (`git describe --tags --abbrev=0`) |
| `build_time` | When the binary was built, UTC RFC3339 |

This is a deliberate cross-tool convention: a tool exposes a `version`
subcommand that, under `-o json`, reports its build in this exact shape, so a
single probe can ask any such tool what build it is. All four keys are always
present, and a value the build could not determine is an empty string. Tools
predating the four-field object report `version` alone; a probe must accept
that and treat the rest as unknown.

`ralph doctor` probes installed binaries this way to annotate them with the
build they report (informational, see the note below), and dates a binary
against its source by `commit`, falling back to `version`.

### Flags

No additional flags (honors the global `--output`).

### Examples

```bash
ralph version
# 2917e73

ralph version -o json | jq -r .commit
# 2917e735a634884fa21ff45a833e2067dc2236be

ralph version -o json | jq -r .build_time
# 2026-08-13T19:32:27Z
```

> Note: the reported version is the *commit* a binary was built from, which is
> useful as build identity. It is intentionally not used to decide whether a
> build is stale — freshness is keyed on the `working_dir` subtree tree hash
> (see [packages](packages.md)), so unrelated commits in the same repo don't
> count as drift.
