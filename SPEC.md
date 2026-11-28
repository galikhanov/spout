# Spout — CLI spec (v1)

Spout is a keyboard launcher where every plugin is a plain executable. Commands print lines; each line names the next command to run and the arguments to give it. Spout shows the lines in a List, runs the command of the Item you pick, and repeats until a final command finishes the chain.

v1 is the CLI only. A macOS app (hotkey, floating panel, terminal surface) will wrap it later.

UI elements use Raycast's names: List, Item, Detail, Alert, ActionPanel, Toast and HUD.

## Example

```
example/demo  ──List──▶  example/demo-colors  ──List──▶  spout/detail "You picked green."
(start)                                                   (built-in)
```

`~/.config/spout/commands/example/demo/main.sh`

```sh
#!/bin/sh
# @spout.start
# @spout.title Demo
# @spout.item spout/detail title
# @spout.item spout/copy-to-clipboard title
# @spout.item example/demo-colors title subtitle
printf 'spout/detail\tShow a message\tHello from Spout!\\nThis is the second line.\n'
printf 'spout/copy-to-clipboard\tCopy "hello" to the clipboard\thello\n'
printf 'example/demo-colors\tPick a color\tred, green or blue\n'
```

`~/.config/spout/commands/example/demo-colors/main.sh`

```sh
#!/bin/sh
# @spout.item spout/detail title
for c in red green blue; do
  printf 'spout/detail\t%s\tYou picked %s.\n' "$c" "$c"
done
```

A chain with an ActionPanel, from `examples/commands/example/`:

```
example/process-list  ──List──▶  example/process-actions  ──ActionPanel──▶  example/process-kill
(start)                                                                      (final return)
```

`example/process-kill/main.sh`

```sh
#!/bin/sh
# @spout.final return
kill -s "$2" "$1" || exit 1
case $2 in KILL) verb="Force quit" ;; *) verb=Quit ;; esac
echo "$verb $3 ($1)"
```

After a kill, Spout skips the ActionPanel, runs `example/process-list` again and shows the message, such as `Quit sleep (68453)`, as a Toast.

## Items

Every line a command prints is an Item. Its producer declares the shape of each kind of Item it prints with an `@spout.item` header (see *Headers*):

```sh
# @spout.item example/process-actions title subtitle keywords accessories
```

```
command<TAB>field1<TAB>field2…<TAB>arg1<TAB>arg2…
```

- `command` is the full name of the command to run when the Item is picked. The producer must declare it with `@spout.item`.
- The fields follow, in the order the declaration lists them.
- Every remaining column is an argument. Arguments are never shown or matched; they are passed to the command as `$1`, `$2`, …, and how many there are is up to the producer and the command.
- Inside any column, `\t`, `\n` and `\\` are decoded. Real tabs and newlines cannot appear in a column, so producers must escape or strip them.

| Field | Meaning |
|---|---|
| `title` | Required in every declaration and must not be empty. Shown, matched, and used in the breadcrumb. |
| `subtitle` | Shown dim after the title. Not matched. |
| `keywords` | Words separated by spaces. Matched together with the title, never shown. |
| `accessories` | Shown dim and right-aligned, such as `0.0% CPU · 1 MB`. Not matched. |

Fields are plain text: ANSI escape sequences are removed, and decoded tabs and newlines are shown as spaces. An empty field means the Item does not have it.

The output is an error (see *Running a command*) if any line:

- has no tab,
- names a command the producer does not declare,
- has fewer columns than its declaration needs, or
- has an empty title.

An Item for `spout/confirm-alert` names two commands: `spout/confirm-alert` itself and, in its first argument, the command it runs. The producer declares both:

```sh
# @spout.item spout/confirm-alert title
# @spout.item example/process-kill title
printf 'spout/confirm-alert\tForce quit %s\texample/process-kill\t%s\tKILL\t%s\n' "$name" "$pid" "$name"
```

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
| `@spout.start` | Listed on the root List. Run with no arguments. |
| `@spout.title <text>` | The title of its Item on the root List. Defaults to the command name. |
| `@spout.item <command> <field>…` | Declares one kind of Item this command prints: the command it names and its fields, in column order. Repeat the header for each command. Required unless the command is final. Commands those commands use are declared in their own files. |
| `@spout.actions` | The List is an ActionPanel: actions about one Item. `@spout.final return` skips it. |
| `@spout.final [hide\|return]` | Finishes the chain instead of printing Items. The value says where Spout goes next and defaults to `hide` (see *After a final command*). |

At startup Spout warns, on the root List, about:

- unknown headers and unknown `@spout.final` values, which are treated as `hide`,
- `@spout.item` declarations that are malformed, repeat a command, name an unknown field or leave out `title`, which are ignored,
- commands that are not final and declare no Items, and final commands that declare some,
- any command named in `@spout.item` that is not installed.

Together, the `@spout.item` headers form the dependency graph of the installed commands.

## Running a command

Spout runs the command's `main` file with the arguments `arg1 arg2 …` and captures stdout and stderr. Arguments are the only input: start commands get none, every other command gets the decoded arguments of the picked Item, and stdin is always `/dev/null`. As a result, v1 commands cannot be interactive. The outcome depends on the exit code, the output, and whether the command is final:

| Exit | Command | Output | Result |
|---|---|---|---|
| 0 | final | anything | The trimmed stdout is the result message. Spout goes where `@spout.final` says. |
| 0 | not final | Items only, all matching its `@spout.item` declarations | A List of those Items. |
| 0 | not final | Items naming a command it does not declare | Detail listing the undeclared commands. |
| 0 | not final | empty | A List showing the EmptyView "No results". |
| 0 | not final | any other line that is not an Item (see *Items*) | Detail showing the offending output. |
| ≠ 0 | any | anything | Detail showing stderr and the exit code. |

If an Item names a command that does not exist, Spout shows a Detail with `no command <name>`.

While a command runs, the current view stays on screen and a spinner appears in the bottom bar once it has run for about 150 ms (see *UI*). Only Esc and Ctrl-C work: Esc kills the command and stays on the current view; Ctrl-C kills it and quits.

### After a final command

| `@spout.final` value | CLI | macOS app (later) |
|---|---|---|
| `hide` (or no value) | Prints the message, if any, to stdout and exits with status 0. | Hides the window and shows the message as a HUD. The next open starts at the root List. |
| `return` | Goes back to the List the Item was picked from, skipping ActionPanels and Alerts, runs that List's command again and shows the message as a Toast. | Same. |

In the CLI, `hide` is an exit because the macOS app will run the CLI in a terminal view, and the CLI exiting is how the app learns to hide its window.

## Navigation

- Spout keeps a navigation stack. The first view is the root List: an Item for every `@spout.start` command, titled with its `@spout.title`.
- **Enter** in a List runs the picked Item's command with its arguments and pushes the result.
- **Esc** pops back to the previous view and shows it exactly as it was: the same search text, cursor and scroll position. Spout does not re-run the previous command, because nothing has happened since it ran.
- After a final command with `return`, Spout does re-run the List it lands on, because the action has probably changed it. The search text stays. The cursor stays on the same Item, found by its command and arguments; if that Item is gone, the cursor stays at the same position.
- **Esc** on the root List exits Spout with status 130.
- **Ctrl-C** exits Spout with status 130 from any view.

## UI

Spout runs as one full-screen program for the whole chain, so moving between views does not redraw the terminal from scratch. It draws no outer frame, because the macOS app's window will be the frame.

Every view ends with a bottom bar:

- On the left, the breadcrumb: the titles of the Items picked so far, starting with `Spout`. The current view's title is the brightest. When the breadcrumb does not fit, its leading titles give way to `…`. For an error Detail, the current title is marked as an error.
- While a command runs, the spinner sits on the step being opened: the picked Item's title, dim, after the breadcrumb. When the command re-runs the current List after a `return`, or runs what an Alert confirmed, the spinner sits on the current view's title instead.
- A Toast replaces the breadcrumb while it shows.
- On the right, the key hints. When the bar is too narrow, hints are dropped first, keeping the Esc hint longest; then the breadcrumb is shortened.

### List

The search bar is the first line, with the number of Items on the right, and the Items are below it. Each Item shows its title, then its subtitle dim, then its accessories dim and right-aligned.

Typing filters the Items. The search text is split on spaces, and an Item is shown when every word fuzzy-matches its title or keywords. Matched Items are ranked by how well they match, and matched characters in the title are highlighted. With no search text, Items keep the order their producer printed them in.

When the search text matches nothing, the EmptyView "No matches" is shown and Enter does nothing.

| Key | Does |
|---|---|
| ↑ / Ctrl-P / Ctrl-K, ↓ / Ctrl-N / Ctrl-J | Move the cursor |
| PgUp, PgDn | Move the cursor a page |
| Enter | Run the Item under the cursor |
| Esc | Pop |
| ←, →, Ctrl-A, Ctrl-E, Ctrl-U, Ctrl-W, Backspace, … | Edit the search text |

### Detail

Full-screen plain text: the text of `spout/detail`, an error, or the message about a missing start command.

| Key | Does |
|---|---|
| ↑, ↓, PgUp, PgDn, Space | Scroll |
| Enter | Close Spout, like `@spout.final hide`. Exits with status 0, or 1 for an error. |
| Esc | Pop |

### Alert

Shown by `spout/confirm-alert`: the title of the Item that opened it, followed by the hints "↵ confirm · esc cancel". Enter runs the confirmed command; Esc pops.

### Toast

A message shown in place of the breadcrumb for about 3 seconds. It is how a `return` final command's message appears.

## Built-ins

| Command | Does | Then |
|---|---|---|
| `spout/open <target>` | Opens a file, app or URL with `open` on macOS or `xdg-open` on Linux. | `hide` |
| `spout/copy-to-clipboard <text>` | Copies the text with `pbcopy`, `wl-copy` or `xclip`, falling back to OSC 52. | `hide`, with the message "Copied to the clipboard" |
| `spout/detail <text>` | Shows the text in a Detail. | — |
| `spout/confirm-alert <command> <arg>…` | Shows an Alert asking whether to run `<command>` with the arguments that follow. | Like an ActionPanel, `@spout.final return` skips it. |

## Implementation

- Written in Go, built as a single binary called `spout`, and released under the MIT license.
- The UI uses Bubble Tea and Lip Gloss; matching uses `github.com/sahilm/fuzzy`.
- Reads commands from `~/.config/spout/commands/`, or from `$XDG_CONFIG_HOME/spout/commands/` when that variable is set.
- The examples in this repository live in `examples/commands/example/`, so linking `~/.config/spout/commands` to `examples/commands` installs them.

## Parked

These are deliberately out of v1. Each can be added later without breaking existing commands:

- **List modes:**
  - Skipping the List for a single Item, for example with a `!command` prefix. This is why `!` is not allowed in names.
  - A live List that re-runs its producer on every keypress, with a debounce. The calculator needs this. It is also how a producer would match fields other than the title and keywords.
- **Item detail:** a pane next to the List describing the highlighted Item, like Raycast's `List.Item.Detail`.
- **Sections:** headings that group the Items of a List.
- **Real columns:** several accessories, each aligned as its own column.
- **Icons.**
- **Markdown in Detail.**
- **Named or typed arguments**, declared in `@spout.item` and checked by Spout.
- **Distribution:** a store that lists start commands. Installing one installs every command it reaches through `@spout.item`; uninstalling removes the commands no other installed start command reaches. Versions are per owner source, a commit or tag of the owner's repository.
- **Short names and aliases**, such as `gh-pr` when only one owner has it.
- **External tools** such as `gh` or `qalc`, declared and checked before running.
- **Caching and generated data.**
- **Root List:** showing a command's Items directly on the root List, for example apps.
- **Types:** Item types that are not command names, such as `file` with several consumers.
- **Interactive commands:** an `@spout.tty` header that hands the terminal to the command uncaptured, so it can prompt or run `ssh`/`vim`. Such a command still gets its input through arguments.
- **Clipboard history.**
- **The macOS app:** SwiftTerm terminal view, global hotkey and floating panel. It starts `spout` through the user's login shell so `PATH` matches their terminal.
