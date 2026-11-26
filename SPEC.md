# Spout — CLI spec (v1)

Spout is a keyboard launcher where every plugin is a plain executable. Commands print lines; each line names the next command to run and the arguments to give it. Spout shows the lines in [fzf](https://github.com/junegunn/fzf), runs the command of the line you pick, and repeats until a final command finishes the chain.

v1 is the CLI only. A macOS app (hotkey, floating panel, terminal surface) will wrap it later.

## Example

```
gh/repos  ──fzf──▶  gh/prs owner/repo  ──fzf──▶  spout/open https://github.com/…/pull/12
(start)                                             (built-in, final)
```

`~/.config/spout/commands/gh/repos.sh`

```sh
#!/bin/sh
# @spout.start
# @spout.title GitHub repos
gh repo list --limit 100 --json nameWithOwner,description --jq '.[] |
  "gh/prs\t\(.nameWithOwner)  \u001b[2m\(.description // "" | gsub("[\t\n]"; " "))\u001b[0m\t\(.nameWithOwner)"'
```

`~/.config/spout/commands/gh/prs.sh`

```sh
#!/bin/sh
gh pr list --repo "$1" --json number,title,url --jq '.[] |
  "spout/open\t#\(.number) \(.title | gsub("[\t\n]"; " "))\t\(.url)"'
```

`~/.config/spout/commands/apps.sh`

```sh
#!/bin/sh
# @spout.start
# @spout.title Applications
mdfind "kMDItemContentType == com.apple.application-bundle" | while IFS= read -r p; do
  printf 'spout/open\t%s\t%s\n' "$(basename "$p" .app)" "$p"
done
```

## Items

Every line a command prints is an item:

```
command<TAB>display<TAB>arg1[<TAB>arg2…]
```

- `command` is the full name of the command to run when this item is picked.
- `display` is what fzf shows and matches against. It may contain ANSI colors. If it is empty, `arg1` is shown instead.
- `arg1…` are passed to the command as `$1`, `$2`, …
- Inside any field, `\t`, `\n` and `\\` are decoded. Real tabs and newlines cannot appear in a field, so producers must escape or strip them.

A line that does not have at least a command and a display field is not an item. Any such line makes the whole output an error (see *Running a command*).

## Commands

- A command is an executable file under `~/.config/spout/commands/`. Spout runs it directly, so it needs a shebang and the executable bit.
- Its name is its path relative to that folder, without the extension: `apps.sh` → `apps`, `gh/prs.sh` → `gh/prs`.
- Names use `a-z`, `0-9` and `-` only, with at most one namespace level: `name` or `plugin/name`.
- Items always use full names. `prs` inside the `gh` plugin does not resolve to `gh/prs`.
- A plugin is a folder of commands. Top-level commands with no namespace are the user's own.
- The `spout/` namespace is reserved for built-ins. A file under `commands/spout/` is ignored, and Spout warns about it.

### Headers

Spout reads any line in the first 20 lines of the file that contains `@spout.<key>` followed by an optional value. The comment syntax around it does not matter (`#`, `//`, …).

| Header | Meaning |
|---|---|
| `@spout.start` | Listed on the root screen. Run with no arguments. |
| `@spout.title <text>` | Name shown on the root screen. Defaults to the command name. |
| `@spout.final` | Finishes the chain. Success closes Spout instead of showing a picker. |

## Running a command

Spout runs `command arg1 arg2 …` and captures stdout and stderr. Arguments are the only input: start commands get none, every other command gets the decoded `arg1…` of the picked item, and stdin is always `/dev/null`. As a result, v1 commands cannot be interactive. The outcome depends on the exit code, the output, and whether the command is final:

| Exit | Command | Output | Result |
|---|---|---|---|
| 0 | final | anything | Spout exits with status 0. |
| 0 | not final | items only | fzf picker with those items. |
| 0 | not final | empty | "No results" screen. |
| 0 | not final | any non-item line | Error screen showing the offending output. |
| ≠ 0 | any | anything | Error screen showing stderr and the exit code. |

If an item names a command that does not exist, Spout shows the error screen with `no command <name>`.

## Navigation

- Spout keeps a stack of steps. The first step is the root screen: an fzf list of every `@spout.start` command, showing each one's title.
- **Enter** in a picker runs the picked item's command with its arguments and pushes the result as a new step.
- **Esc** in a picker, on the "No results" screen, or on an error screen pops back to the previous step and shows it again. Spout does not re-run the previous command.
- **Esc** on the root screen exits Spout with status 130, as fzf does.

## Built-ins

All built-ins are final.

| Command | Does |
|---|---|
| `spout/open <target>` | Opens a file, app or URL with `open` on macOS or `xdg-open` on Linux. |
| `spout/copy <text>` | Copies the text with `pbcopy`, `wl-copy` or `xclip`, falling back to OSC 52. |
| `spout/show <text>` | Shows the text full screen. Esc goes back; any other key exits. |

## Picker

The picker is the user's own `fzf`, which must be on `PATH`, so `FZF_DEFAULT_OPTS` still applies. Spout feeds fzf `index<TAB>display` lines and runs it with `--layout=reverse --delimiter '\t' --with-nth 2.. --ansi`. Because the reverse layout is passed after `FZF_DEFAULT_OPTS`, it overrides any layout set there, so pickers and text screens both read from the top. It maps the chosen index back to the parsed item, so the display text never has to be parsed again.

## Implementation

- Written in Go, built as a single binary called `spout`, and released under the MIT license.
- Reads commands from `~/.config/spout/commands/`, or from `$XDG_CONFIG_HOME/spout/commands/` when that variable is set.

## Parked

These are deliberately out of v1. Each can be added later without breaking existing commands:

- **Picker modes:**
  - Skipping the picker for a single item, for example with a `!command` prefix. This is why `!` is not allowed in names.
  - A live picker that re-runs its producer on every keypress, with a debounce. The calculator needs this.
- **Plugin distribution:** a command repository, and plugins declaring dependencies on commands from it.
- **Root screen:** showing a command's items directly on the root screen, for example apps.
- **Types:** item types as aliases for command names.
- **Interactive commands:** an `@spout.tty` header that hands the terminal to the command uncaptured, so it can prompt or run `ssh`/`vim`. Such a command still gets its input through arguments.
- **Clipboard history.**
- **The macOS app:** SwiftTerm terminal view, global hotkey and floating panel. It starts `spout` through the user's login shell so `PATH` matches their terminal.
