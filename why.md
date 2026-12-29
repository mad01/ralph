# why ralph

## The problem

A machine's setup is spread over dotfiles, shell aliases, cloned repos and
tools built from source. A setup script handles the first day. After that it
drifts: running it again overwrites or repeats work, nobody knows which files
it created, and a second machine needs a slightly different version.

## Why its own tool

A symlink manager covers the dotfiles and stops there. ralph also covers what
the dotfiles need around them: shell config, repos, and tools that must be
built, in an order that respects their dependencies. One command brings all of
it up to date, and one report says what changed.

A project can also ship its install recipe next to its code. ralph reads
recipes from other git repos, so the steps to install a tool change in the same
commit as the tool.

## Why this shape

- **A declared end state.** The config says what should exist, and ralph works
  out what to do. A run with no change does nothing, so running it often is
  safe.
- **It records what it made.** ralph keeps a manifest of what each recipe owns.
  Dropping a recipe can then remove its files, and cleanup never touches a path
  outside the manifest ([docs/adr/0001](docs/adr/0001-cleanup-removes-only-through-saferemove.md)).
- **It keeps what it cannot judge.** When a pull failed or a recipes directory
  is missing, cleanup removes nothing
  ([docs/adr/0003](docs/adr/0003-cleanup-keeps-what-it-cannot-judge.md)).
- **One config for many machines.** Hosts and profiles pick what applies where,
  and a local overlay holds what belongs to one machine.
- **Plain files and git.** TOML in, JSON state, and the system's own `git` and
  shell. There is no server and no daemon.

## Non-goals

- ralph is no package manager. It builds and installs the tools a config names,
  and has no registry and no version solver.
- It manages the machine it runs on, and no remote hosts.
- It stores no secrets. Keep them out of the dotfiles repo.
- It does not watch for changes. Something has to run `ralph up`.
- Released binaries are for macOS on Apple silicon. Other platforms build from
  source.
