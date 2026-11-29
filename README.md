# Spout

Spout is a keyboard launcher for the terminal where every command is a plain executable. A command prints lines, each line is an Item, and a few comment headers at the top of the file say what each Item can do. Spout shows the Items in a searchable List and runs the action you pick, which can open another command's List, until a final command finishes the chain.

There is no SDK and no plugin runtime: if you can write a shell script that prints tab-separated lines, you can write a Spout command.

This README covers the commands API. [SPEC.md](SPEC.md) has the complete rules.

## Quick start

```bash
go build -o bin/spout .
```

```bash
mkdir -p ~/.config/spout && ln -s "$PWD/examples/commands" ~/.config/spout/commands
```

```bash
bin/spout
```

The second step installs the examples in [examples/commands/example/](examples/commands/example/). Use `$XDG_CONFIG_HOME/spout/commands` instead if you set that variable.

## Your first command

A command is a folder `<owner>/<command>/` with one executable file named `main` in it, with any extension:

```
~/.config/spout/commands/
  jane/
    hello/
      main.sh      → jane/hello
```

`jane/hello/main.sh`:

```sh
#!/bin/sh
# @spout.root "Say Hello"
# @spout.output hud
echo "Hello from Spout!"
```

```bash
chmod +x ~/.config/spout/commands/jane/hello/main.sh
```

`@spout.root` lists it on the root List as "Say Hello". `@spout.output hud` makes it a final command: it finishes the chain instead of printing Items, and its stdout is the result message, shown in a HUD. In the terminal, Spout exits and prints `Hello from Spout!`.

## A command that prints a List

Most commands print Items. Each Item is one line of tab-separated columns:

```
kind<TAB>column…
```

The headers declare which kinds of Item the command prints, which columns each kind has, and what its actions run. From [examples/commands/example/apps/main.sh](examples/commands/example/apps/main.sh):

```sh
#!/bin/sh
# @spout.root Applications
# @spout.item app title path
# @spout.action app "Open {title}" spout/open {path}
# @spout.action app "Copy path" spout/copy {path}
mdfind "kMDItemContentType == com.apple.application-bundle" | while IFS= read -r p; do
  printf 'app\t%s\t%s\n' "$(basename "$p" .app)" "$p"
done
```

- `@spout.item app title path` declares a kind called `app` with two columns. `title` is a field, which Spout shows and searches. `path` is not a field, so it is an argument: never shown, only passed to actions.
- `printf 'app\tSafari\t/Applications/Safari.app\n'` is an `app` Item titled `Safari` whose `path` is `/Applications/Safari.app`.
- Each `@spout.action` adds an action to the kind. `{path}` and `{title}` are filled in from the Item's columns.
- Enter runs the first action, Ctrl-Enter the second, and Ctrl-K opens the ActionPanel with all of them.

Arguments are never shown or searched. They carry whatever the actions need, such as a path, a PID or a URL.

## Chaining commands

An action can run any command, not just a built-in. If that command prints Items, Spout pushes its List, and Esc goes back. From [examples/commands/example/demo/main.sh](examples/commands/example/demo/main.sh) and [demo-colors/main.sh](examples/commands/example/demo-colors/main.sh):

```sh
#!/bin/sh
# @spout.root Demo
# @spout.item colors title subtitle
# @spout.action colors "Pick a color" example/demo-colors
printf 'colors\tPick a color\tred, green or blue\n'
```

```sh
#!/bin/sh
# @spout.item color title
# @spout.action color "Show" spout/detail "You picked {title}."
# @spout.action color "Copy {title}" spout/copy {title}
for c in red green blue; do
  printf 'color\t%s\n' "$c"
done
```

`example/demo-colors` has no `@spout.root`, so it is not on the root List: it is only reached through the action. An action does not care what its command outputs.

## Commands

- Every command is named `owner/command`, both parts using `a-z`, `0-9` and `-`. The owner is usually a GitHub username.
- The folder holds exactly one executable `main` file, with a shebang and the executable bit. Anything else in the folder, such as data files and helpers, belongs to the command. A command runs in its own folder, so [example/emoji](examples/commands/example/emoji/main.sh) reads `data/emoji.tsv` by that relative path.
- Files directly in an owner folder and hidden files are ignored.
- The `spout` owner is reserved for the built-ins.
- Actions always use full names: `jane/gh-pr`, never `gh-pr`.

## Headers

Headers sit in the comment block at the top of the `main` file, so any language works. A header is any line there that contains `@spout.<key>`, whatever comment syntax surrounds it (`#`, `//`, `--`, `;`, `/*` or `*`; a closing `*/` is not part of the value). The block ends at the first line of code.

| Header | Meaning |
|---|---|
| `@spout.root [--confirm] [<title>]` | Listed on the root List with this title, which defaults to the command name. Enter shows **Open** for a command that opens a view and **Run** for a final one. Run with no arguments. |
| `@spout.item <kind> <column>…` | Declares a kind of Item and the names of its columns, in order. Repeat for each kind. |
| `@spout.action <kind> [--confirm] <title> <command> [<arg>…]` | Declares an action of a kind. Repeat for each action, in order. |
| `@spout.output list\|detail\|toast\|hud` | Where Spout shows what the command prints. Defaults to `list`. |

`@spout.output` names where the command's stdout goes:

| Output | Shows stdout as | Then |
|---|---|---|
| `list` (default) | Items in a List, which is pushed | The List's actions continue the chain. |
| `detail` | Markdown in a Detail, which is pushed | Esc goes back. |
| `toast` | A message in a Toast | Spout re-runs the List the action came from. Use it for actions that change that List, such as killing a process. |
| `hud` | A message in a HUD | Spout closes. In the terminal it prints the message and exits with status 0. |

`toast` and `hud` commands are *final*: they finish the chain. Only `list` commands declare `@spout.item`.

Spout checks the headers at startup and shows warnings on the root List: unknown headers, malformed declarations, placeholders a kind does not declare, argument columns no action uses, and actions that run a command which is not installed.

## Items

| Field | Meaning |
|---|---|
| `title` | Required in every kind and must not be empty. Shown and searched. |
| `subtitle` | Shown dim after the title. |
| `keywords` | Space-separated words that are searched but not shown. |
| `accessories` | Shown dim on the right, such as `0.0% CPU · 1 MB`. |
| `detail` | Markdown shown in a pane next to the List (see *Item detail*). |

- Each line has one column for each name its kind lists, in that order. A column named after a field is shown or searched; any other column is an argument, which only actions use.
- One command can print several kinds, and one List can mix them. Kind names are local to the command that declares them.
- Inside a column, `\t`, `\n` and `\\` are decoded, so escape real tabs and newlines. ANSI escapes are stripped from fields. Only `detail` keeps its line breaks; the other fields show them as spaces.
- A line that does not match its kind (more or fewer columns than it declares, an empty title, an undeclared kind) turns the whole output into an error Detail, which shows each such line and why it is not an Item.

## Actions

```sh
# @spout.action <kind> [--confirm] <title> <command> [<arg>…]
```

The value is split like a shell would split it, with `"…"`, `'…'` and backslash escapes, but nothing is expanded. The title and every argument are templates filled in from the Item:

| Placeholder | Becomes |
|---|---|
| `{name}` | The Item's column of that name, a field such as `{title}` or an argument such as `{path}`. The kind must declare it. |
| `{{`, `}}` | A literal `{` or `}`. |

`--confirm` shows an Alert before the action runs. Use it when the action cannot be undone, such as Force quit in [example/process-list](examples/commands/example/process-list/main.sh). `@spout.root` takes the same flag, and its Alert asks with the command's title, as in [example/empty-trash](examples/commands/example/empty-trash/main.sh):

```sh
# @spout.root --confirm "Empty Trash"
```

Confirmation belongs to the action, not the command: another List's action that runs `example/empty-trash` asks only if it is marked `--confirm` too.

## Item detail

A kind with the `detail` field shows the Markdown of the Item under the cursor in a pane to the right of the List, like Raycast's `List.Item.Detail`. [example/screenshots](examples/commands/example/screenshots/main.sh) previews each screenshot with an image:

```sh
# @spout.item screenshot title subtitle accessories detail path
printf 'screenshot\t%s\t%s\t%s\t![](<%s>)\t%s\n' "$name" "$dir" "$size" "$path" "$path"
```

- The detail is printed with the Item, so keep it cheap to produce and short: it is cut at 8 KB, and the pane does not scroll. For anything slow or long, add an action that pushes a Detail.
- Put a path in `<…>` when it may contain spaces.
- The pane needs a window at least 72 columns wide and takes half of it; accessories make way for it.

## Markdown

A Detail and the detail pane render Markdown as GitHub does, and keep every line break, so plain text keeps its lines. Errors are shown as plain text.

An image, `![alt](destination)`, is drawn where it appears, on lines of its own. The destination is a local path, a `file:` URL, or a `data:` URI. A relative path starts from the folder of the command that printed the Markdown, so Markdown passed to another command, such as `spout/detail`, needs absolute paths. Spout reads PNG, JPEG and GIF. An image is drawn at its own size, shrunk to fit but never enlarged. Terminals with the kitty graphics protocol, such as Kitty, Ghostty and Rex, draw it at full resolution; other terminals get half blocks.

## Running

A command runs in its own folder and gets its input only from its arguments: root commands get none, others get what their action filled in, and stdin is `/dev/null`. Pass paths as absolute paths, since the command that gets them runs in another folder. Spout captures stdout and stderr.

| Exit | Output | Result |
|---|---|---|
| 0 | `list` | A List of the Items, or "No results" for empty output. |
| 0 | `detail` | A Detail showing stdout as Markdown. To show an image, print Markdown that links to it, not the image itself. |
| 0 | `toast`, `hud` | The trimmed stdout is the message. |
| ≠ 0 | any | A Detail showing stderr and the exit code. |

## Built-ins

Built-ins are ordinary shell commands of the `spout` owner, shipped inside the binary. Their sources are in [internal/spout/builtins/spout/](internal/spout/builtins/spout/).

| Command | Does |
|---|---|
| `spout/open <target>` | Opens a file, app or URL with `open` or `xdg-open`. Output `hud`. |
| `spout/copy <text>` | Copies the text, with OSC 52 as a fallback. Output `hud`. |
| `spout/copy-file <path>` | Copies a file: images as image data, other files as a file. Output `hud`. |
| `spout/reveal <path>` | Shows a file selected in Finder or the Linux file manager. Output `hud`. |
| `spout/detail <text>…` | Shows its arguments, one per line, in a Detail, as Markdown. Output `detail`. |
