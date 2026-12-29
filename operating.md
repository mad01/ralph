# operating ralph

ralph applies a TOML config to this machine: symlinks, copies, shell config,
git repos, build hooks and packages. `{{.Bin}} up` makes the machine match the
config, and a second run with no change does nothing.

## how it runs

ralph is a command that starts, works and exits. It has no daemon and no port.
`{{.Bin}} up` pulls the dotfiles repo, recipe sources and packages, then
applies the config phase by phase and prints a report. `{{.Bin}} up --no-sync`
skips the pulls. The exit code is 0 for a clean run, 1 for a failure and 2 for
warnings only. `-o json` puts the report on stdout.

`up`, `apply`, `sync` and `clean` hold one lock for the whole run. A second run
fails at once with `another ralph run is in progress`.

A build or package has 10 minutes by default (its `timeout` field changes
that). Builds and hooks run with no terminal, so a sudo prompt inside one fails
at once instead of waiting.

## where config and state live

The config is {{.ConfigPath}}. An optional
`config.local.toml` next to it holds settings for this machine only. The state directory is {{.StateDir}}:

- `{{.StateDir}}/.recipe_state`: what each recipe owns. Cleanup reads it.
- `{{.StateDir}}/.builds_state`: which builds and packages ran, and from what.
- `{{.StateDir}}/.lock`: the run lock, with the holder's process ID.
- `{{.StateDir}}/generated/`: the shell files your rc file sources.
- `{{.StateDir}}/pkg/`: package clones, unless `packages_dir` says otherwise.
- `{{.StateDir}}/sources/`: checkouts of remote recipe sources.

RALPH_CONFIG names another config file, and the state then lives next to that
file. RALPH_STATE_DIR moves the state alone. `{{.Bin}} config` prints the paths
in use.

ralph keeps no log file. The run report is the record, so rerun with
`--verbose` to see every item.

## failure modes

`another ralph run is in progress`: wait for that run. The lock goes away when
its process ends, also after a crash, so never delete `.lock`.

The config does not load: the error names the file and the cause. An unknown
`depends_on` name or a dependency cycle fails here too. Nothing was applied.

A build or package fails: the report has the item and its error. Items that
depend on it are skipped. Run `{{.Bin}} up --build=NAME` to run one build hook
again.

A package does not rebuild after a change: ralph compares the source folder's
content, so a commit elsewhere in that repo does not count. `{{.Bin}} up
--force` rebuilds regardless. A deleted binary needs neither; a plain
`{{.Bin}} up` restores it when `install_path` is declared.

`.recipe_state` does not parse: the next `{{.Bin}} up` moves it to
`.recipe_state.corrupt-<UTC time>`, starts a fresh one and exits 2. Cleanup then
no longer knows what older runs created. For a broken `.builds_state`, run
`{{.Bin}} up --reset-builds`.

The rc file is refused: its `RALPH MANAGED BLOCK` markers do not pair up.
Restore the missing marker or delete the stray one. The content before ralph's
last write is in `<rc file>.ralph.bak`.

Cleanup removed nothing: a sync step failed in the same run, or a recipes
directory is missing. ralph keeps what it cannot judge and says so in a warning.
Fix that, then run `{{.Bin}} clean --dry-run` to see what would go.

A file at a target was replaced: ralph renamed the old one to
`<target>.bak.<timestamp>` first, unless the run used `--overwrite`.

## version skew

`{{.Bin}} version -o json` prints the version, commit, tag and build time of the
ralph on PATH. A state file with a newer schema than this ralph knows makes
`{{.Bin}} doctor` fail: upgrade ralph.

For a build or package with `version_check = true`, doctor asks the installed
binary the same question and warns when the source changed after that build.
After updating ralph, `{{.Bin}} up` can print upgrade notes that recipe sources
gained. It shows their steps and never runs them.

## first moves when something is off

1. `{{.Bin}} doctor` checks the config, state files, links, repos, packages and
   rc files.
2. `{{.Bin}} up --dry-run` shows what a run would do.
3. `{{.Bin}} config --effective` prints the merged config, with recipes and
   this machine's filters applied.
4. `{{.Bin}} graph` shows the build order, and `{{.Bin}} state show` what each
   recipe owns.
5. `{{.Bin}} up --verbose` for the detail of every item.
