# Spout — CLI spec (v1)

Spout is a keyboard launcher where every plugin is a plain executable. Commands print lines, and each line is an Item. The command's header says which actions each kind of Item has: what to run, with which arguments. Spout shows the Items in a List and runs an action of the Item you pick. An action that runs another producer opens its List, and the chain goes on until a final command finishes it.

v1 is the CLI only. A macOS app (hotkey, floating panel, terminal surface) will wrap it later.

UI elements use Raycast's names: List, Item, Detail, Alert, ActionPanel, Action, Toast and HUD.

## Example

```
example/demo  ──Pick a color──▶  example/demo-colors  ──Show──▶  spout/detail "You picked green."
(root)                                                           (built-in)
```

`~/.config/spout/commands/example/demo/main.sh`

```sh
#!/bin/sh
# @spout.root Demo
# @spout.item message title
# @spout.item text title
# @spout.item colors title subtitle
# @spout.action message "Show" spout/detail {1}
# @spout.action text "Copy" spout/copy-to-clipboard {1}
# @spout.action colors "Pick a color" example/demo-colors
printf 'message\tShow a message\tHello from Spout!\\nThis is the second line.\n'
printf 'text\tCopy "hello" to the clipboard\thello\n'
printf 'colors\tPick a color\tred, green or blue\n'
```

`~/.config/spout/commands/example/demo-colors/main.sh`

```sh
#!/bin/sh
# @spout.item color title
# @spout.action color "Show" spout/detail "You picked {title}."
# @spout.action color "Copy {title}" spout/copy-to-clipboard {title}
for c in red green blue; do
  printf 'color\t%s\n' "$c"
done
```

A List whose Items have several actions, from `examples/commands/example/`:

```
example/process-list  ──Quit sleep──▶  example/process-kill
(root)                                 (output toast)
```

`example/process-list/main.sh` (shortened)

```sh
#!/bin/sh
# @spout.root "Kill Process"
# @spout.item process title subtitle keywords accessories
# @spout.action process "Quit {title}" example/process-kill {1} TERM {title}
# @spout.action process --confirm "Force quit {title}" example/process-kill {1} KILL {title}
# @spout.action process "Copy PID" spout/copy-to-clipboard {1}
# @spout.action process "Copy path" spout/copy-to-clipboard {2}
printf 'process\t%s\tpid %s\t%s\t%s\t%s\t%s\n' "$name" "$pid" "$pid" "$usage" "$pid" "$path"
```

`example/process-kill/main.sh`

```sh
#!/bin/sh
# @spout.output toast
kill -s "$2" "$1" || exit 1
case $2 in KILL) verb="Force quit" ;; *) verb=Quit ;; esac
echo "$verb $3 ($1)"
```

Enter quits the process under the cursor and Ctrl-Enter force quits it after an Alert. Ctrl-K opens the ActionPanel with all four actions. After a kill, Spout runs `example/process-list` again and shows the message, such as `Quit sleep (68453)`, as a Toast.

## Items

Every line a command prints is an Item:

```
kind<TAB>field1<TAB>field2…<TAB>arg1<TAB>arg2…
```

- `kind` names one of the kinds the producer declares with `@spout.item` (see *Headers*). A kind is a label local to its producer, like a variable name: two producers can both have a kind called `file`, and they have nothing to do with each other. One List can mix several kinds.
- The fields follow, in the order the kind's declaration lists them.
- Every remaining column is an argument. Arguments are never shown or matched; actions pick them by position (see *Actions*). How many there are is up to the producer.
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
- names a kind the producer does not declare,
- has fewer columns than its kind's fields need,
- has fewer arguments than its kind's actions use, or
- has an empty title.

## Actions

An action is what an Item does: a title, the command it runs and that command's arguments. Each kind declares its actions in order with `@spout.action`, and every Item of that kind gets them:

```sh
# @spout.action <kind> [--confirm] <title> <command> [<arg>…]
```

- The value is split into words like a shell would: words are separated by spaces, `"…"` and `'…'` quote, and a backslash escapes the next character outside single quotes. Nothing is expanded.
- `--confirm` asks before running the action, with an Alert titled by the action's title (see *Alert*). It is for actions that cannot be undone, such as Force quit. `@spout.root` takes the same flag for the root List. Confirmation belongs to the action, not the command: an action that runs a command another List confirms asks only if it is marked `--confirm` itself.
- `<command>` is the full name of a command or a built-in.
- The title and the arguments are templates, filled in from the Item:

| Placeholder | Becomes |
|---|---|
| `{1}`, `{2}`, … | The Item's first, second, … argument. |
| `{@}` | All of the Item's arguments, each as its own argument. Only allowed as a whole argument, and not in the title. |
| `{title}`, `{subtitle}`, `{keywords}`, `{accessories}` | That field of the Item. The kind must declare it. |
| `{{`, `}}` | A literal `{` or `}`. |

An action does not care what its command outputs. If the command is final, it finishes the chain (see *Toast and HUD*). If it prints Items, Spout pushes its List: that is how one List leads to the next.

The first action of a kind is its primary action, run with Enter. The second, if there is one, runs with Ctrl-Enter. Every action is in the Item's ActionPanel, opened with Ctrl-K.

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
- The `spout` owner is reserved for built-ins, which ship inside the binary (see *Built-ins*). A folder `commands/spout/` is ignored, and Spout warns about it.
- Actions always use full names. `gh-pr` inside `jane/gh-repo` does not resolve to `jane/gh-pr`.

### Headers

Headers are read from the top of the `main` file, the header block. It ends at the first line that is not blank, not a comment (starting with `#`, `//`, `--`, `;`, `/*` or `*`) and does not contain `@spout.`. In the block, any line that contains `@spout.<key>` followed by an optional value is a header. The comment syntax around it does not matter.

| Header | Meaning |
|---|---|
| `@spout.root [--confirm] [<title> [<action title>]]` | Lists the command on the root List, as an Item titled `<title>` with one action titled `<action title>`, and runs it from there with no arguments. The title defaults to the command name and the action title to `Open`. The value is split into words like an `@spout.action` value, so a title with spaces is quoted. `--confirm` works as it does there and needs an action title, which the Alert asks with. A root command has no Item, so its titles cannot use placeholders; `{{` and `}}` still stand for `{` and `}`. |
| `@spout.item <kind> <field>…` | Declares one kind of Item this command prints: its name and its fields, in column order. A kind name uses `a-z`, `0-9` and `-`. Repeat the header for each kind. Required when the command's output is `list`, and not allowed otherwise. |
| `@spout.action <kind> …` | Declares one action of a kind (see *Actions*). Repeat it for each action, in order. Every kind needs at least one. |
| `@spout.output list\|detail\|toast\|hud` | Where Spout shows what the command prints, and so where it goes next. Defaults to `list` (see *Running a command*). |

At startup Spout warns, on the root List, about the following. The declaration a warning is about is ignored:

- unknown headers, and unknown or repeated `@spout.output` values; an unknown value is treated as `list`,
- `@spout.root` declarations that are malformed, repeated, use an unknown flag or placeholders, or use `--confirm` without an action title; a malformed one leaves the command off the root List,
- `@spout.item` declarations that are malformed, repeat a kind, name an unknown field or leave out `title`,
- `@spout.action` declarations that are malformed, name an undeclared kind, use an unknown flag or placeholder, or use a field their kind does not declare,
- kinds with no action, which are dropped,
- `list` commands that declare no kinds, and commands of any other output that declare some,
- any command an action runs that is not installed.

Together, the `@spout.action` headers form the dependency graph of the installed commands.

## Running a command

Spout runs the command's `main` file with its arguments and captures stdout and stderr. Arguments are the only input: root commands get none, every other command gets the arguments its action filled in, and stdin is always `/dev/null`. As a result, v1 commands cannot be interactive. The outcome depends on the exit code, what the command prints, and its `@spout.output`. A command whose output is `toast` or `hud` is a *final* command: it finishes the chain with a message instead of opening a view.

| Exit | `@spout.output` | Prints | Result |
|---|---|---|---|
| 0 | `toast`, `hud` | anything | The trimmed stdout is the result message (see *Toast and HUD*). |
| 0 | `detail` | anything | A Detail showing stdout, without its trailing newlines. |
| 0 | `list` | Items only, all of declared kinds | A List of those Items. |
| 0 | `list` | Items of kinds it does not declare | Detail listing the undeclared kinds. |
| 0 | `list` | empty | A List showing the EmptyView "No results". |
| 0 | `list` | any other line that is not an Item (see *Items*) | Detail showing the offending output. |
| ≠ 0 | any | anything | Detail showing stderr and the exit code. |

If an action runs a command that does not exist, Spout shows a Detail with `no command <name>`.

While a command runs, the current view stays on screen and a spinner appears in the bottom bar once it has run for about 150 ms (see *UI*). Only Esc and Ctrl-C work: Esc kills the command and stays on the current view; Ctrl-C kills it and quits.

### Toast and HUD

| `@spout.output` | CLI | macOS app (later) |
|---|---|---|
| `toast` | Stays on the List the action was run from, runs that List's command again and shows the message as a Toast. | Same. |
| `hud` | Prints the message, if any, to stdout and exits with status 0. | Hides the window and shows the message as a HUD. The next open starts at the root List. |

In the CLI, `hud` is an exit because the macOS app will run the CLI in a terminal view, and the CLI exiting is how the app learns to hide its window.

## Navigation

- Spout keeps a navigation stack. The first view is the root List: an Item for every `@spout.root` command, with the title and the one action its `@spout.root` declares. A root command that is final runs straight from it, as Raycast runs commands from root search: `example/lock-screen` locks the screen on Enter.
- Running an action whose command prints Items, or shows a Detail, pushes the result. The Item's title is added to the breadcrumb.
- **Esc** pops back to the previous view and shows it exactly as it was: the same search text, cursor and scroll position. Spout does not re-run the previous command, because nothing has happened since it ran.
- After a `toast` command, Spout does re-run the List the action was run from, because the action has probably changed it. The search text stays. The cursor stays on the same Item, found by its kind and arguments; if that Item is gone, the cursor stays at the same position.
- **Esc** on the root List exits Spout with status 130.
- **Ctrl-C** exits Spout with status 130 from any view.

## UI

Spout runs as one full-screen program for the whole chain, so moving between views does not redraw the terminal from scratch. It draws no outer frame, because the macOS app's window will be the frame.

Every view ends with a bottom bar:

- On the left, the breadcrumb: the titles of the Items picked so far, starting with `Spout`. The current view's title is the brightest. While an ActionPanel or Alert is open, the title of its Item is added. When the breadcrumb does not fit, its leading titles give way to `…`. For an error Detail, the current title is marked as an error.
- While a command runs, the spinner sits on the step being opened: the title of the Item whose action runs, dim, after the breadcrumb. When the command re-runs the current List after a `toast` command, the spinner sits on the current view's title instead.
- A Toast replaces the breadcrumb while it shows.
- On the right, the key hints. On a List, the first one names the primary action of the Item under the cursor, such as `↵ Quit sleep`. When the bar is too narrow, hints are dropped first, keeping the Esc hint longest; then the breadcrumb is shortened.

### List

The search bar is the first line, with the number of Items on the right, and the Items are below it. Each Item shows its title, then its subtitle dim, then its accessories dim and right-aligned.

Typing filters the Items. The search text is split on spaces, and an Item is shown when every word fuzzy-matches its title or keywords. Matched Items are ranked by how well they match, and matched characters in the title are highlighted. With no search text, Items keep the order their producer printed them in.

When the search text matches nothing, the EmptyView "No matches" is shown and Enter does nothing.

| Key | Does |
|---|---|
| ↑ / Ctrl-P, ↓ / Ctrl-N / Ctrl-J | Move the cursor |
| PgUp, PgDn | Move the cursor a page |
| Enter | Run the primary action of the Item under the cursor |
| Ctrl-Enter | Run its second action, if it has one. Needs a terminal that reports Ctrl-Enter, such as Ghostty, kitty, WezTerm or iTerm2; elsewhere it reaches Spout as Enter. |
| Ctrl-K | Open the ActionPanel |
| Esc | Pop |
| ←, →, Ctrl-A, Ctrl-E, Ctrl-U, Ctrl-W, Backspace, … | Edit the search text |

### ActionPanel

The actions of the Item under the cursor, in a box over the bottom right of the List, which is dimmed behind it. The List's search text and cursor stay as they are. Each row is an action's title. The first two rows show `↵` and `ctrl-↵`, the keys that run them straight from the List. The panel is as tall as its actions, up to 8 rows, and scrolls past that. It has no search.

| Key | Does |
|---|---|
| ↑ / Ctrl-P, ↓ / Ctrl-N | Move the cursor |
| Enter, Ctrl-Enter | Run the action under the cursor |
| Esc, Ctrl-K | Close the panel |

### Detail

Full-screen plain text: the output of a `@spout.output detail` command such as `spout/detail`, an error, or the message about missing root commands.

| Key | Does |
|---|---|
| ↑, ↓, PgUp, PgDn, Space | Scroll |
| Enter | Close Spout, like a `hud` command. A Detail has no actions, so there is nothing else for Enter to do. Exits with status 0, or 1 for an error. |
| Esc | Pop |

### Alert

Shown over the List before an action marked `--confirm` runs, whether from the List or the ActionPanel, and on the root List before a `@spout.root --confirm` command runs. Its question is the action's title, such as "Force quit sleep?" or, on the root List, "Empty the Trash?". It is followed by "↵ confirm · esc cancel". Enter runs the action; Esc goes back to the List.

### Toast

A message shown in place of the breadcrumb for about 3 seconds. It is how a `toast` command's message appears.

## Built-ins

Built-ins are ordinary commands of the `spout` owner, written in shell like any other. They ship inside the `spout` binary, and at startup Spout writes them to its cache, once per version of their files, and loads them with the installed commands.

| Command | Does | Header |
|---|---|---|
| `spout/open <target>` | Opens a file, app or URL with `open` on macOS or `xdg-open` on Linux. | `@spout.output hud` |
| `spout/copy-to-clipboard <text>` | Copies the text with `pbcopy`, `wl-copy` or `xclip`, falling back to OSC 52. Its message is "Copied to the clipboard". | `@spout.output hud` |
| `spout/detail <text>…` | Shows its arguments, one per line, in a Detail. | `@spout.output detail` |

The root List is not a command. Spout builds it from the root commands it found.

## Implementation

- Written in Go, built as a single binary called `spout`, and released under the MIT license.
- The UI uses Bubble Tea and Lip Gloss; matching uses `github.com/sahilm/fuzzy`.
- Reads commands from `~/.config/spout/commands/`, or from `$XDG_CONFIG_HOME/spout/commands/` when that variable is set.
- Writes the built-ins to `builtins/<hash>/` in its cache folder: `$XDG_CACHE_HOME/spout/` when that variable is set, otherwise the system's, such as `~/Library/Caches/spout/` on macOS. The hash names the version of their files, so a newer binary never runs an older copy. The built-ins' sources live in `internal/spout/builtins/`.
- The examples in this repository live in `examples/commands/example/`, so linking `~/.config/spout/commands` to `examples/commands` installs them.

## Parked

These are deliberately out of v1. Each can be added later without breaking existing commands:

- **List modes:**
  - Skipping the List for a single Item, for example with a `!command` prefix. This is why `!` is not allowed in names.
  - A live List that re-runs its producer on every keypress, with a debounce. The calculator needs this. It is also how a producer would match fields other than the title and keywords.
- **Action shortcuts:** keys for actions past the second, like Raycast's `shortcut`, as another `@spout.action` flag.
- **Per-Item actions:** hiding some of a kind's actions on one Item. Today a producer declares a second kind instead.
- **Item detail:** a pane next to the List describing the highlighted Item, like Raycast's `List.Item.Detail`.
- **Sections:** headings that group the Items of a List.
- **Real columns:** several accessories, each aligned as its own column.
- **Icons.**
- **Markdown in Detail.**
- **Named or typed arguments**, declared in `@spout.item` and checked by Spout.
- **Distribution:** a store that lists root commands. Installing one installs every command it reaches through `@spout.action`; uninstalling removes the commands no other installed root command reaches. Versions are per owner source, a commit or tag of the owner's repository.
- **Short names and aliases**, such as `gh-pr` when only one owner has it.
- **External tools** such as `gh` or `qalc`, declared and checked before running.
- **Caching and generated data.**
- **Root List:** showing a command's Items directly on the root List, for example apps.
- **Live subtitles on the root List:** a root command's subtitle showing current state, such as "currently on" for Toggle Dark Mode. Spout would have to run code to build the root List, which today it builds from headers alone.
- **Interactive commands:** an `@spout.tty` header that hands the terminal to the command uncaptured, so it can prompt or run `ssh`/`vim`. Such a command still gets its input through arguments.
- **Clipboard history.**
- **The macOS app:** SwiftTerm terminal view, global hotkey and floating panel. It starts `spout` through the user's login shell so `PATH` matches their terminal.
