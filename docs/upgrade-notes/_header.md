# Upgrading

Steps to run after you update ralph.

`ralph notes generate` writes this page from the note files in `docs/upgrade-notes/` when a release is cut. Between releases, the newest notes are only in that folder, and `ralph notes show` lists them.

## Reading this page

Entries are newest first. Each one has a heading with the date, the components and a title, then these lines:

- `Change:` what changed, with the pull request number.
- `Run:` the commands to run after the update.
- `Verify:` a command, and the output that shows the step worked.
- `Since:` the first release that carries the change.

`ralph version -o json` prints the `tag` of the build you run. To list only the entries between your old version and your new one, run this in a ralph checkout:

```sh
ralph notes show --component ralph --from <your old version> --to <your new version>
```

A release that no entry names needs no steps.

## Adding a note

A pull request that changes what a user must do after an update adds one note file to `docs/upgrade-notes/`. Examples: a state file that moves, a config key that is renamed, a command that is removed, a command to run once. A change that needs no step from the user adds no note.

The file is named `<id>.yaml` and has the fields `id`, `date`, `components`, `since`, `title`, `change`, `run` and `verify`:

```yaml
id: ralph-state-files-follow-config  # the file name without .yaml
date: 2026-11-13                     # the day the change landed
components: [ralph]
since: [ralph unreleased]            # the release step fills in the version
title: State files follow the config file
change: |
  [#69](https://github.com/mad01/ralph/pull/69). ralph keeps its state next to the config file.
run: |
  Only when you set `RALPH_CONFIG`: move `.recipe_state` next to your config file.
verify: |
  `ralph config` prints that directory on its `state dir:` line.
```

Write `run` as commands a user can paste, and say who needs the step when it is not everyone. Write `verify` so that it also passes for a user who already did the step.

`ralph notes check` checks the form of every note, and the test suite runs the same check. The pull request does not regenerate this page. The `ralph-upgrade-note` skill (`ralph install-skills`) walks an agent through writing a note.

## Cutting a release

The release workflow writes the new version into the notes and rebuilds this page on the release pull request, so the tag holds both. The release notes link to this page at the tag.
