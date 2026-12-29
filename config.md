# ralph configuration

This page says where the config lives and what can move it. Every section and
key is in the [configuration reference](docs/configuration.md), and splitting a
config into recipes is in [docs/recipes.md](docs/recipes.md).

## Where config lives

| File | Holds |
|---|---|
| `~/.config/ralph/config.toml` | The config. `ralph init` writes a first one. |
| `config.local.toml`, next to it | Optional overlay for one machine, such as its `profiles`. It wins over the main file; keep it out of git. |
| `recipe.toml` files | Parts of the config, in the dotfiles repo or in a remote recipe source. |
| `overrides.toml` in a recipe source | Turns recipes on or off. It ranks between `config.toml` and `config.local.toml`. |

ralph keeps its state in the directory that holds the config file.
`ralph config` prints the paths in use, and `ralph config --effective` prints
the merged result with recipes and filters applied.

## Environment variables

| Variable | Effect |
|---|---|
| `RALPH_CONFIG` | Path of the config file. The file must exist, except for `ralph init`, which creates it. |
| `RALPH_STATE_DIR` | Directory for the state, wherever the config is. |
| `XDG_CONFIG_HOME` | The config is `$XDG_CONFIG_HOME/ralph/config.toml` when `RALPH_CONFIG` is not set. |
| `SHELL` | Picks the rc file to edit when `shell.name` is not set. |
| `ZDOTDIR` | Directory of the `.zshrc` ralph edits for zsh. |

A dotfile template can also read any variable with the `env` function, see
[docs/templating.md](docs/templating.md).

## Example

```toml
dotfiles_repo_path = "~/.dotfiles"

[dotfiles.bashrc]
source = ".bashrc"
target = "~/.bashrc"

[shell.aliases.g]
command = "git"

[recipes_config]
auto_discover = true
```

More complete setups are in [examples/](examples/).
