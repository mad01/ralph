# Security

ralph runs as your user and changes files in your home directory. It also runs
the hooks and builds that your config and your recipe sources declare. That is
its job, so a recipe source is code you trust: anyone who can push to it can run
commands on your machine at the next `ralph up`. Pin a source to a commit to
control when it changes.

These count as security issues:

- ralph removes or overwrites a file that the config and its manifest do not
  name, or removes anything outside `$HOME`.
- A value that should be data, such as a URL, a ref or an env value, runs as a
  command.
- A dry run, or a command that only reads, changes the machine.
- ralph sends local data off the machine.

## Reporting a vulnerability

Use GitHub's private vulnerability reporting: open the Security tab of this
repository and choose "Report a vulnerability". That keeps the details out of
the public issue list until a fix has shipped.

Include the output of `ralph version -o json` and steps to reproduce.

## What to expect

This is a one-person project. Reports get an acknowledgement within a week.
Fixes ship as a normal release, with a line in `CHANGELOG.md`.

## Supported versions

Only the latest release gets fixes. Releases are tagged `vX.Y.Z`.
