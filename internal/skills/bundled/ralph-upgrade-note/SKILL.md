---
name: ralph-upgrade-note
description: Write or check an upgrade note, the note file in docs/upgrade-notes/ that tells a user what to run after an update. Use when a change moves a state file, renames a config key, removes a command or flag, or needs a command run once; when asked "does this need an upgrade note"; or when reviewing a note someone else wrote.
---

# Upgrade notes

An upgrade note tells a user what to do after they update. Each note is one
YAML file, the note file, in `docs/upgrade-notes/`. This skill turns one change
into one note file, the same way every time. Decide whether a note is needed,
fill in the input, write the note file, then check it.

## 1. Decide whether a note is needed

A note is needed only when a user who updates must do a step, or ends up with
a setup that is broken, different, or carrying leftovers. In practice:

| The change | Note |
|---|---|
| Moves or renames a state file, a directory, or a generated file | yes |
| Renames or removes a config key, a command, or a flag | yes |
| Changes a default so an existing setup behaves differently | yes |
| Needs a command run once (an import, a rebuild, a cleanup run) | yes |
| Leaves something behind that ralph will not remove | yes |
| Adds a feature: a command, a flag, or a config key with a safe default | no |
| Changes output, messages or formatting | no |
| Fixes a bug with no change to files or config | no |
| Refactors, or changes docs or tests only | no |

When the answer is no, stop and report `needed: false` with the reason. Do not
add a note to be safe: every note is a step a user reads after an update.

## 2. Fill in the input

Collect these facts from the diff and the pull request before writing a word
of the note. A field you cannot fill is a question to answer, not a blank to
skip.

```yaml
pr: 69                     # pull request number
title: State files follow the config file   # names the change
change: >                  # what is different for the user, one or two sentences
  ralph keeps its state in the directory that holds the config file.
  Before, the state was always in ~/.config/ralph.
who: >                     # "everyone", or the condition that makes the step needed
  only when the config file is not ~/.config/ralph/config.toml
when: before the first ralph up   # order constraint, or "any time"
steps:                     # commands a user can paste, in order
  - export RALPH_STATE_DIR=~/.config/ralph   # in your shell rc file
skipped: >                 # what happens to a user who does not do the step
  the first run starts from empty state: builds rerun, cleanup removes nothing
verify:
  command: ralph config
  expect: the state dir line names the directory you chose, and no warning prints
  passes_when_already_done: true     # must be true; rewrite the check if not
detectable: true           # can ralph doctor see a machine that missed the step?
```

## 3. Write the note file

The note file is `docs/upgrade-notes/<id>.yaml`:

```yaml
id: ralph-state-files-follow-config
date: 2026-11-13
components: [ralph]
since: [ralph unreleased]
title: State files follow the config file
change: |
  [#69](https://github.com/mad01/ralph/pull/69). ralph keeps its state in the directory that holds the config file. Before, the state was always in `~/.config/ralph`.
run: |
  only when your config file is not `~/.config/ralph/config.toml`. Without this step the first run starts from empty state. Before the first `ralph up`, export `RALPH_STATE_DIR=~/.config/ralph` in your shell rc file.
verify: |
  `ralph config` prints the directory you chose on its `state dir:` line.
```

1. `id`: short, lowercase letters, digits and dashes, and names the change. It
   is the file name without `.yaml`, and no other note uses it.
2. `date`: the day the change lands, as `YYYY-MM-DD`.
3. `components`: what the change touches. In ralph that is `[ralph]`.
4. `since`: `[ralph unreleased]`. The release step fills in the version.
5. `title`: names the change in a few words.
6. `change`: what changed for the user, with the pull request number as
   `#NNN`. ralph's notes write it as a link, as above.
7. `run`: commands a user can paste, in order, not a description of them. Say
   who needs the step when it is not everyone, and what happens without it.
8. `verify`: a command and the output that shows the step worked. It must also
   pass for a user who already did the step.

The page prints `Change:`, `Run:` and `Verify:` before each text, so the text
reads on from the label. Write short sentences and use the same word for the
same thing. Leave out em dashes.

Do not paste the pull request summary into the note. A reviewer reads the
summary; the note is for a user who updates. Say what is different on their
machine and what they run, and leave out how the code got there.

Do not edit `docs/UPGRADING.md`, and do not run `ralph notes generate` in the
pull request. The release step generates the page: before the tag is pushed,
`ralph notes fill ralph X.Y.Z`, then `ralph notes generate`, and the result is
committed. Two open pull requests that both regenerate the page conflict.

Then report the result in this shape:

```yaml
needed: true
reason: the state directory moves for users with RALPH_CONFIG set
file: docs/upgrade-notes/ralph-state-files-follow-config.yaml
pr_body: the same steps, in one or two lines
doctor_check: exists | added | not detectable
checked: ralph notes check --components ralph passes
```

## 4. Check it

From a ralph checkout (use `go run ./cmd/ralph` when the installed ralph has
no `notes` command):

```bash
ralph notes check --components ralph
go test ./...
```

`ralph notes check` prints each problem as `<file>: <problem>` and exits 1.
It finds an id that is not the file name, a date that is not `YYYY-MM-DD` and
an empty field. It also finds a `change` with no `#NNN`, and a `since` item in
the wrong form or with another component. The test `TestRepoNotesFollowTheForm`
(`upgradenotes/repo_notes_test.go`) runs the same check, and CI runs it on every
pull request. `ralph notes show` prints the notes the way a user reads them.

The check reads the form only. `run` and `verify` need a reader: run them in a
scratch setup (see "Running ralph safely" in the repo's `CLAUDE.md`) and
confirm `verify` fails before the step and passes after it.

## Reviewing a note someone else wrote

Rebuild the input in step 2 from the note text alone. A field you cannot fill
is a finding: "the note does not say who needs this", "verify gives no
expected output". Then check each point:

- [ ] The change needs a step from the user (step 1). If not, the finding is
      "drop the note".
- [ ] The file is `<id>.yaml`, and the id is short, lowercase, with dashes,
      and names the change.
- [ ] `date` is the day the change lands, and `since` is `ralph unreleased`.
- [ ] `change` says what changed for the user, names the pull request as
      `#NNN`, and is not the pull request summary.
- [ ] `run` gives commands to paste and says who needs them.
- [ ] `verify` gives a command and the output to look for, and passes for a
      user who already did the step.
- [ ] The pull request does not touch `docs/UPGRADING.md`.
- [ ] `ralph notes check --components ralph` passes.

## Other repos

Every repo that uses the package `github.com/mad01/ralph/upgradenotes` has the
same note form, the same check and the same `ralph notes` commands. Pass
`--dir` when its notes are not in `docs/upgrade-notes/`. Three things differ:

- Several components. `components` names each one the change touches, and
  `since` holds one item for each component whose release carries the change,
  for example `[belt unreleased, harvest unreleased]`.
- `main only`. A repo that deploys from its main branch writes
  `since: [main only]` for a change that no release carries.
- The component list. Pass the repo's own list to the check, such as
  `ralph notes check --components belt,harvest`, and fill one component per
  release: `ralph notes fill belt X.Y.Z`.

Follow that repo's `docs/upgrade-notes/_header.md` for the rest, such as when
its page is generated.
