# Spout — CLI spec (v1)

Spout is a keyboard launcher where every plugin is a plain executable. Commands print lines; each line names the next command to run and the arguments to give it. Spout shows the lines in [fzf](https://github.com/junegunn/fzf), runs the command of the line you pick, and repeats until a final command finishes the chain.

v1 is the CLI only. A macOS app (hotkey, floating panel, terminal surface) will wrap it later.

## Example

```
example/demo  ──fzf──▶  example/demo-colors  ──fzf──▶  spout/show "You picked green."
(start)                                                 (built-in)
```

`~/.config/spout/commands/example/demo/main.sh`

```sh
#!/bin/sh
# @spout.start
# @spout.title Demo
# @spout.items spout/show spout/copy example/demo-colors
# @spout.preview example/demo-preview
printf 'spout/show\tShow a message\tHello from Spout!\\nThis is the second line.\n'
printf 'spout/copy\tCopy "hello" to the clipboard\thello\n'
printf 'example/demo-colors\tPick a color\n'
```

`~/.config/spout/commands/example/demo-colors/main.sh`

```sh
#!/bin/sh
# @spout.items spout/show
for c in red green blue; do
  printf 'spout/show\t%s\tYou picked %s.\n' "$c" "$c"
done
```

A chain with an action panel, from `examples/commands/example/`:

```
example/process-list  ──fzf──▶  example/process-actions  ──fzf──▶  example/process-kill
(start)                         (menu)                              (final return)
```

`example/process-kill/main.sh`

```sh
#!/bin/sh
# @spout.final return
kill -s "$2" "$1" || exit 1
case $2 in KILL) verb="Force quit" ;; *) verb=Quit ;; esac
echo "$verb $3 ($1)"
```

After a kill, Spout skips the action panel, runs `example/process-list` again and shows the message, such as `Quit sleep (68453)`, as a toast.

## Items

Every line a command prints is an item:

```
command<TAB>display<TAB>arg1[<TAB>arg2…]
```

- `command` is the full name of the command to run when this item is picked. The producer must list it in `@spout.items`, and for `spout/confirm`, the command in `arg1` too.
- `display` is what fzf shows and matches against. It may contain ANSI colors. If it is empty, `arg1` is shown instead.
- `arg1…` are passed to the command as `$1`, `$2`, …
- Inside any field, `\t`, `\n` and `\\` are decoded. Real tabs and newlines cannot appear in a field, so producers must escape or strip them.

A line that does not have at least a command and a display field is not an item. Any such line makes the whole output an error (see *Running a command*).

## Commands

```
~/.config/spout/commands/
  jane/                     ← an owner, usually a GitHub username
    gh-repo/
      main.sh               → jane/gh-repo
      data/…                ← anything else in the folder belongs to the command
    gh-pr/
      main.py               → jane/gh-pr
    README.md               ← files directly in an owner folder are ignored
```

- Every command is named `owner/command`. Both parts use `a-z`, `0-9` and `-` only.
- A command is a folder, `<owner>/<command>/`. Spout runs the executable file in it named `main`, with any extension or none, so it needs a shebang and the executable bit. A folder with no `main` file, or with more than one, is skipped with a warning.
- Everything else in a command folder belongs to that command, such as data files and helper scripts. Commands do not share files.
- Files directly in an owner folder, and hidden files and folders anywhere, are ignored.
- The `spout` owner is reserved for built-ins. A folder `commands/spout/` is ignored, and Spout warns about it.
- Items always use full names. `gh-pr` inside `jane/gh-repo` does not resolve to `jane/gh-pr`.

### Headers

Spout reads any line in the first 20 lines of the `main` file that contains `@spout.<key>` followed by an optional value. The comment syntax around it does not matter (`#`, `//`, …).

| Header | Meaning |
|---|---|
| `@spout.start` | Listed on the root screen. Run with no arguments. |
| `@spout.title <text>` | Name shown on the root screen. Defaults to the command name. |
| `@spout.items <name>…` | The commands this command's own items may name, separated by spaces. Commands those commands use are declared in their own files. |
| `@spout.menu` | The list is a menu about one item, such as an action panel. `@spout.final return` skips it. |
| `@spout.preview <name>` | The command that describes the highlighted item (see *Picker*). |
| `@spout.final [hide\|return]` | Finishes the chain instead of printing items. The value says where Spout goes next and defaults to `hide` (see *After a final command*). |

At startup Spout warns, on the root screen, about any command named in `@spout.items` or `@spout.preview` that is not installed, and about unknown `@spout.final` values, which are treated as `hide`. Together, the `@spout.items` and `@spout.preview` headers form the dependency graph of the installed commands.

## Running a command

Spout runs the command's `main` file with the arguments `arg1 arg2 …` and captures stdout and stderr. Arguments are the only input: start commands get none, every other command gets the decoded `arg1…` of the picked item, and stdin is always `/dev/null`. As a result, v1 commands cannot be interactive. The outcome depends on the exit code, the output, and whether the command is final:

| Exit | Command | Output | Result |
|---|---|---|---|
| 0 | final | anything | The trimmed stdout is the result message. Spout goes where `@spout.final` says. |
| 0 | not final | items only, all naming commands in `@spout.items` | fzf picker with those items. |
| 0 | not final | items naming a command not in `@spout.items` | Error screen listing the undeclared commands. |
| 0 | not final | empty | "No results" screen. |
| 0 | not final | any non-item line | Error screen showing the offending output. |
| ≠ 0 | any | anything | Error screen showing stderr and the exit code. |

If an item names a command that does not exist, Spout shows the error screen with `no command <name>`.

### After a final command

| `@spout.final` value | CLI | macOS app (later) |
|---|---|---|
| `hide` (or no value) | Prints the message, if any, to stdout and exits with status 0. | Hides the window and shows the message as a HUD. The next open starts at the root screen. |
| `return` | Goes back to the list the item was picked from, skipping `@spout.menu` lists, runs that list's command again and shows it with the message as a toast. | Same. |

In the CLI, a toast is a line in fzf's footer (`--footer`), shown on the next screen only. A text screen shows it above its key hints.

In the CLI, `hide` is an exit because the macOS app will run the CLI in a terminal view, and the CLI exiting is how the app learns to hide its window.

## Navigation

- Spout keeps a stack of steps. The first step is the root screen: an fzf list of every `@spout.start` command, showing each one's title.
- **Enter** in a picker runs the picked item's command with its arguments and pushes the result as a new step.
- **Esc** in a picker, on the "No results" screen, or on an error screen pops back to the previous step and shows it again. Spout does not re-run the previous command, because nothing has happened since it ran.
- After a final command with `return`, Spout does re-run the list it lands on, because the action has probably changed it.
- **Esc** on the root screen exits Spout with status 130, as fzf does.

## Built-ins

| Command | Does | Then |
|---|---|---|
| `spout/open <target>` | Opens a file, app or URL with `open` on macOS or `xdg-open` on Linux. | `hide` |
| `spout/copy <text>` | Copies the text with `pbcopy`, `wl-copy` or `xclip`, falling back to OSC 52. | `hide`, with the message "Copied to the clipboard" |
| `spout/show <text>` | Shows the text full screen. Esc goes back; any other key exits. | — |
| `spout/confirm <command> <arg>…` | Asks before running `<command>` with the arguments that follow. Shows a list with one item, "Yes, continue", and the hint "esc cancel". Picking it runs the command; Esc goes back. | It is a menu, so `@spout.final return` skips it. |

An item for `spout/confirm` names two commands, so its producer lists both in `@spout.items`:

```sh
# @spout.items spout/confirm example/process-kill
printf 'spout/confirm\tForce quit %s\texample/process-kill\t%s\tKILL\t%s\n' "$name" "$pid" "$name"
```

## Picker

The picker is the user's own `fzf`, which must be on `PATH`, so `FZF_DEFAULT_OPTS` still applies. Spout feeds fzf `index<TAB>display` lines and runs it with `--layout=reverse --delimiter '\t' --with-nth 2.. --ansi`. Because the reverse layout is passed after `FZF_DEFAULT_OPTS`, it overrides any layout set there, so pickers and text screens both read from the top. It maps the chosen index back to the parsed item, so the display text never has to be parsed again.

Previews are provisional. When the list's producer has `@spout.preview <name>`, fzf shows a preview pane on the right. For the highlighted item, Spout runs `<name>` with the item's command name followed by its arguments and shows its stdout, which may contain ANSI colors. Passing the command name lets one preview describe a mixed list, such as an action panel. If the preview command fails, the pane shows its stderr.

## Implementation

- Written in Go, built as a single binary called `spout`, and released under the MIT license.
- Reads commands from `~/.config/spout/commands/`, or from `$XDG_CONFIG_HOME/spout/commands/` when that variable is set.
- The examples in this repository live in `examples/commands/example/`, so linking `~/.config/spout/commands` to `examples/commands` installs them.

## Parked

These are deliberately out of v1. Each can be added later without breaking existing commands:

- **Picker modes:**
  - Skipping the picker for a single item, for example with a `!command` prefix. This is why `!` is not allowed in names.
  - A live picker that re-runs its producer on every keypress, with a debounce. The calculator needs this.
- **Distribution:** a store that lists start commands. Installing one installs every command it reaches through `@spout.items` and `@spout.preview`; uninstalling removes the commands no other installed start command reaches. Versions are per owner source, a commit or tag of the owner's repository.
- **Short names and aliases**, such as `gh-pr` when only one owner has it.
- **External tools** such as `gh` or `qalc`, declared and checked before running.
- **Caching and generated data.**
- **Root screen:** showing a command's items directly on the root screen, for example apps.
- **Types:** item types that are not command names, such as `file` with several consumers.
- **Interactive commands:** an `@spout.tty` header that hands the terminal to the command uncaptured, so it can prompt or run `ssh`/`vim`. Such a command still gets its input through arguments.
- **Clipboard history.**
- **The macOS app:** SwiftTerm terminal view, global hotkey and floating panel. It starts `spout` through the user's login shell so `PATH` matches their terminal.
