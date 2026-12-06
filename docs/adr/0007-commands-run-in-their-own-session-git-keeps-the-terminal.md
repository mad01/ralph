# ADR-0007: External commands run in their own session, and git keeps ralph's terminal

**Date:** 2026-12-06
**Status:** Accepted

**Scope:** `internal/execx`, `cmd/ralph/commands/root.go` (`stopOnSignal`), and the callers in `internal/hooks`, `internal/packages`, `internal/tool`, `internal/gitutil` and `cmd/ralph/commands/cmd_doctor.go`. Recorded from the code on 2026-12-06; the decision is older.

## Context

ralph runs user commands (builds, package builds, lifecycle hooks, tool
checks, service restarts) and git. A build is often a shell that runs
make, and either may leave a process in the background.

#68 started every command in its own session, which makes it the leader
of its own process group. One signal to the group then reaches the shell,
the make it runs and anything left in the background, so a timeout or
Ctrl-C stops all of them. #68 also gave hooks, git calls and tool checks a
timeout. In its own session a command has no controlling terminal, so a
prompt on `/dev/tty` fails at once instead of stopping on SIGTTIN until
its timeout.

Under #68, git's ssh passphrase, host-key and credential prompts failed
the same way. #70 moved git back into ralph's process group, with the
terminal, so those prompts work.

The alternatives were not recorded.

## Decision

- Every external command runs through `internal/execx` under a context
  with a timeout.
- Every command except git uses `execx.Command` (builds and package
  builds through `execx.Shell`):
  - It starts in its own session (`Setsid`), with no controlling terminal.
  - A timeout sends SIGTERM to the whole process group, then SIGKILL after
    a 2 s grace.
- Git uses `execx.TerminalCommand`:
  - It stays in ralph's process group and keeps the terminal, so it can
    prompt.
  - A timeout signals git's own process only. `WaitDelay` bounds `Wait`
    when a helper such as ssh keeps the output pipe open.
- The terminal's Ctrl-C reaches ralph alone. `stopOnSignal` catches
  SIGINT, SIGTERM and SIGHUP, stops every running command with
  `execx.TerminateAll` (which also refuses new starts), and exits with 128
  plus the signal number.

## Consequences

- A build, hook or tool check cannot prompt on the terminal. A step that
  runs `sudo` and asks for a password fails at once.
- A git command that times out is stopped, but a helper it started, such
  as ssh, is not.
- The terminal's Ctrl-C never reaches a command in its own session. It
  stops those commands only because `stopOnSignal` forwards it.
