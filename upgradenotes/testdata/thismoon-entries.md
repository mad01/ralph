## 2026-11-24 brain, ask: the service and the ask skill are removed

Change: thismoon #571. The brain service is retired. The service, its recipe, the ask skill and its recipe leave the repo. The eval harness drops the `brain-cli` profile, the brain cases and fixtures, the vault graders, and the `-include-pending` and `-fixtures` flags. The vault is your data: no step here deletes it, and keeping it is your call.

Run: on every machine, since the recipes landed on all of them. In this order:

1. In the consuming repo, delete the overlay recipe that depends on `packages.brain`. It links the config, clones the vault, pulls the models, warms the indexes and ships the srt layer `~/.config/srt/brain-serve.local.json`. Also delete the brain entry in the agent-sync `servers.json`, the `brain` route in the d-man routes file, and any hook, hint or skill that runs `brain` or the brain MCP tools. Merge it before the next `ralph up` pulls this change. While a recipe still names `packages.brain`, ralph validation fails.
2. With ralph: `ralph up --enable-cleanup`. The first apply after a recipe removal needs the flag. The recipe's `pre_uninstall` hook runs `t-man remove brain-serve`, which stops the agent on port 7427. Cleanup then removes `~/code/bin/brain`, the srt link `~/.config/srt/brain-serve.json`, the skill links `~/.claude/skills/ask` and `~/.agents/skills/ask`, and what the overlay linked. If `t-man list` still shows `brain-serve`, run `t-man remove brain-serve`. Without ralph: run `t-man remove brain-serve`, then `rm -f ~/code/bin/brain ~/.config/srt/brain-serve.json ~/.config/srt/brain-serve.local.json ~/.claude/skills/ask ~/.agents/skills/ask`.
3. Run `claude mcp remove brain --scope user`. agent-sync registers servers at user scope, and `mcp.prune` is off by default, so dropping the entry from `servers.json` leaves brain registered. With prune on, sync already removed it and this command reports a missing name. On Codex, delete the `[mcp_servers.brain]` table from `~/.codex/config.toml`.
4. Run `rm -f ~/.config/srt/merged/brain-serve.json`. srt-run wrote it at each launch, so no recipe tracks it.

These stay, and nothing reads them now: the config folder `~/.config/brain/`, the state folder `~/.local/state/brain/` (the indexes, the semantic stores and the graph layout cache) and the t-man logs under `~/Library/Logs/brain-serve`. Whether to delete them is your call. If the state folder holds a `worktrees/` folder, run `git worktree prune` in the shared vault after you delete it. If the overlay pulled Ollama models for brain (its defaults were `nomic-embed-text` and `llama3.2:3b`), other tools may use them, so check before `ollama rm`. The vault repos stay where the config pointed.

Verify: `ls ~/code/bin/brain ~/.config/srt/brain-serve.json ~/.config/srt/brain-serve.local.json ~/.config/srt/merged/brain-serve.json ~/.claude/skills/ask ~/.agents/skills/ask` prints `No such file or directory` for every path. `t-man list` shows no `brain-serve`. `claude mcp list` has no `brain` entry.

Since: main only.

## 2026-11-23 harvest: the tool and its skill are removed

Change: thismoon #570. The harvest tool is retired. The tool, its recipe and the harvest skill leave the repo. The example Claude settings template drops the `SessionEnd` hook that ran `harvest-env session-end`, and the example belt config drops the `custom_hints.harvest` example.

Run: on every machine, since the recipe landed on all of them. In this order:

1. Only on a machine that turned harvest on: in the consuming repo, delete the `SessionEnd` command hook that runs `~/code/bin/harvest-env session-end` from the Claude settings template. Delete the `custom_hints.harvest` entry from the belt config. Delete the sandbox layer that ships `~/.config/srt/harvest.local.json`, and any `HARVEST_` variable the repo sets. Do this first. Once the binary is gone, the hook fails at every session end, and the hint fails at every session start with a belt warn event.
2. With ralph: `ralph up --enable-cleanup`. The first apply after a recipe removal needs the flag. It removes `~/code/bin/harvest`, the launcher links `~/code/bin/harvest-env` and `~/code/bin/harvest-step`, the srt link `~/.config/srt/harvest.json` and the skill links `~/.claude/skills/harvest` and `~/.agents/skills/harvest`. It also applies the edits from step 1. Without ralph: make the step 1 edits in `~/.claude/settings.json` and `~/.config/belt/config.yaml`, then run `rm ~/code/bin/harvest ~/code/bin/harvest-env ~/code/bin/harvest-step ~/.config/srt/harvest.json ~/.config/srt/harvest.local.json ~/.claude/skills/harvest ~/.agents/skills/harvest`.
3. Run `rm -f ~/.config/srt/merged/harvest.json` and `rm -rf ~/.local/state/harvest`. srt-run wrote the merged settings at each launch, so no recipe tracks them. The state folder holds only the harvest log and the per-session marks, and nothing reads it now.

Verify: `ls ~/code/bin/harvest ~/code/bin/harvest-env ~/code/bin/harvest-step ~/.config/srt/harvest.json ~/.config/srt/harvest.local.json ~/.config/srt/merged/harvest.json ~/.claude/skills/harvest ~/.agents/skills/harvest ~/.local/state/harvest` prints `No such file or directory` for every path. `grep -c harvest-env ~/.claude/settings.json` prints `0`. `belt doctor` lists no `harvest` custom hint.

Since: main only.

## 2026-11-20 belt: the main-checkout guard keeps main checkouts read-only

Change: thismoon #511. `belt hook write` and `belt hook bash` run a new guard, main-checkout. It judges an Edit or Write of a file in a repo's main checkout, and a git command that changes one: commit, checkout or switch to another branch, reset, merge, rebase, stash and the like. Its reason hands over the `git worktree add` command for a linked worktree. Read-only git and a fast-forward pull of the default branch still run there, and a linked worktree is never judged. The guard is on by default in `hint` mode: the call goes through and the reason reaches the model beside the result. It applies to subagents too. A store that commits straight to its default branch gets the hint on every write until the belt config exempts it, and `direct_main_repos` does not exempt it.

Run: two steps, in this order.

1. With ralph: `ralph up` on every machine, so `~/code/bin/belt` knows the guard and its two modes. Without ralph: `make -C tools/belt install`. An older belt rejects `guards.main-checkout.mode` with either value and then denies every tool call, so the binary goes first.
2. In the consuming repo's belt config, list the repos whose workflow is direct work in the main checkout under `guards.main-checkout.allow_repos` (canonical `host/owner/repo`), and a store with no origin remote under `guards.main-checkout.exclude_paths`. Set `worktree_root` where worktrees live somewhere other than `~/.worktrees`, and `mode: deny` on a machine class that should enforce the rule. Then `ralph up` again, or edit `~/.config/belt/config.yaml` by hand without ralph.

Verify: `belt doctor` lists `main-checkout` on `bash` and on `write`, each with `(mode: hint, worktree_root: ~/.worktrees, exempt: <n> repos, <n> paths)` or the values you set. `belt check write --file <a file in a main checkout> --content x` prints a `hint  main-checkout` line and exits 0, and for a file in an exempt store it prints `allow main-checkout`.

Since: belt unreleased.

## 2026-11-15 harvest: a new tool saves session knowledge to the brain inbox

Change: thismoon #505. `harvest` is a new tool with a skill of the same name. When a Claude Code session ends, it reads what the user and the assistant wrote, asks a model which facts are worth keeping, and writes those to the brain inbox as raw captures. `ralph up` installs the binary, its two launchers, its sandbox settings and the skill. Nothing runs until the consuming repo adds the hook, so a machine that skips the steps below has the tool installed and idle.

Run: only on a machine that should harvest. With ralph: in the consuming repo, add a `SessionEnd` command hook that runs `~/code/bin/harvest-env session-end` to the Claude settings template. Add a belt `custom_hints.harvest` entry with `event: session-start` and `command: [harvest, hint]`. Add the machine's sandbox layer for the label `harvest`, with the grants `recipes/harvest/CLAUDE.md` lists under "What the consuming repo adds". Then run `ralph up` and start a new session. Without ralph: run `make -C tools/harvest install`, then link `recipes/harvest/harvest-env.sh` to `~/code/bin/harvest-env`, `recipes/harvest/harvest-step.sh` to `~/code/bin/harvest-step`, `recipes/harvest/harvest.srt.json` to `~/.config/srt/harvest.json` and `skills/harvest` to `~/.claude/skills/harvest`, and add the same hook, hint and layer by hand.

Verify: `harvest doctor` prints `all checks passed`. After the next session ends, `tail -3 ~/.local/state/harvest/harvest.log` shows a `done` or `skip` line with that session's id.

Since: harvest unreleased.

## 2026-11-14 srtspec, speak: the srt-run launcher path moves to the srtspec recipe

Change: thismoon #500. The `srt-run` shim and the `dotfiles.srt_run` link move from the speak recipe to the srtspec recipe, with a new build, `builds.srtspec_chmod_srt_run`, that keeps the shim executable. Every sandboxed service here orders against that build. `~/code/bin/srt-run`, its command line and the denial log path are unchanged. `builds.speak_chmod_scripts` stays and depends on the new build, so a consuming repo's hook that names it still validates and still runs after the shim is executable.

Run: `ralph up`. It points `~/code/bin/srt-run` at `recipes/srtspec/srt-run.sh` in the sources cache and renames the old link to `~/code/bin/srt-run.bak.<timestamp>`. That backup points at a file that is gone; delete it. Between the sources pull and the relink the launcher path dangles for a moment, so a sandboxed process that starts right then fails once; running processes are not affected. In the consuming repo, a hook that orders against `builds.speak_chmod_scripts` only for `srt-run` can name `builds.srtspec_chmod_srt_run` instead. Make that edit after this change is on main: ralph validates the config before it pulls the sources cache, so on the first run pull the cache by hand.

Verify: `readlink ~/code/bin/srt-run` ends in `recipes/srtspec/srt-run.sh`, and `test -x ~/code/bin/srt-run` succeeds.

Since: main only.
