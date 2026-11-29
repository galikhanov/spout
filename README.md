# Spout

Spout is a keyboard launcher for the terminal where every command is a plain executable. A command prints lines, each line is an Item, and a few comment headers at the top of the file say what each Item can do. Spout shows the Items in a searchable List and runs the action you pick, which can open another command's List, until a final command finishes the chain.

There is no SDK and no plugin runtime: if you can write a shell script that prints tab-separated lines, you can write a Spout command.

This README walks through writing commands. [SPEC.md](SPEC.md) is the reference, with every header, field, placeholder and rule.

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

A command is a folder `<owner>/<command>/` with one executable file named `main` in it, with any extension. The owner is usually your GitHub username:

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

`@spout.root` lists it on the root List as "Say Hello". `@spout.output hud` makes it a final command: it finishes the chain instead of printing Items, and its stdout is the result message, shown in a HUD. On the root List, Enter reads **Run** for a final command and **Open** for one that opens a view. In the terminal, Spout exits and prints `Hello from Spout!`.

Headers live in the comment block at the top of the file, whatever the comment syntax, so a command can be written in any language.

## A command that prints a List

Most commands print Items, one per line, as tab-separated columns: the kind, then one column for each name the kind declares. From [examples/commands/example/apps/main.sh](examples/commands/example/apps/main.sh):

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

Besides `title`, the fields are `subtitle`, shown dim after the title; `keywords`, searched but not shown; `accessories`, shown on the right; and `detail`, shown next to the List (see *Showing details*). Every other column is an argument, such as a path, a PID or a URL. One command can print several kinds, each with its own columns and actions.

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

`example/demo-colors` has no `@spout.root`, so it is not on the root List: it is only reached through the action. Actions always name commands in full, as `owner/command`.

## Where the output goes

`@spout.output` says what Spout does with a command's stdout:

- `list`, the default: the Items of a List, as above.
- `detail`: Markdown, shown in a Detail.
- `toast`: a message. Spout runs the List the action came from again and shows the message in a Toast, so it suits actions that change that List. [example/process-kill](examples/commands/example/process-kill/main.sh) kills a process, and the process list comes back without it.
- `hud`: a message. Spout closes and shows it.

A command that exits with a non-zero status shows its stderr instead.

## Asking first

`--confirm` shows an Alert before an action runs. Use it when the action cannot be undone, such as Force quit in [example/process-list](examples/commands/example/process-list/main.sh):

```sh
# @spout.action process --confirm "Force quit {title}" example/process-kill {pid} KILL {title}
```

`@spout.root` takes the same flag, and its Alert asks with the command's title, as in [example/empty-trash](examples/commands/example/empty-trash/main.sh):

```sh
# @spout.root --confirm "Empty Trash"
```

## Showing details

A kind with the `detail` field shows the Markdown of the Item under the cursor in a pane to the right of the List. [example/screenshots](examples/commands/example/screenshots/main.sh) previews each screenshot with an image:

```sh
# @spout.item screenshot title subtitle accessories detail path
printf 'screenshot\t%s\t%s\t%s\t![](<%s>)\t%s\n' "$name" "$dir" "$size" "$path" "$path"
```

The detail is printed with every Item, so keep it short and cheap to produce. For anything slow or long, add an action that opens a Detail.

Markdown is GitHub's, and images are drawn where they appear: at full resolution in terminals with the kitty graphics protocol, such as Kitty, Ghostty and Rex, and with half blocks elsewhere. Put a path in `<…>` when it may contain spaces.

## Built-ins

The `spout` owner is reserved for built-ins, which ship inside the binary:

- `spout/open <target>` opens a file, app or URL.
- `spout/copy <text>` copies text to the clipboard.
- `spout/copy-file <path>` copies a file, and an image as image data.
- `spout/reveal <path>` shows a file in Finder or the Linux file manager.
- `spout/detail <text>…` shows its arguments as Markdown in a Detail.

## Good to know

- A command runs in its own folder, so it reads its own files by relative paths, as [example/emoji](examples/commands/example/emoji/main.sh) reads `data/emoji.tsv`. Paths it passes to other commands, including image paths in Markdown it passes to `spout/detail`, should be absolute.
- A command gets its input only from its arguments, and stdin is empty.
- Escape tabs, newlines and backslashes inside a column as `\t`, `\n` and `\\`.
- A line that does not match its kind turns the whole output into an error Detail, which shows each such line and why.
- Spout checks the headers at startup and shows what is wrong on the root List, such as a misspelt field or an action that runs a command which is not installed.

## Reference

SPEC.md covers each part in full: [Items](SPEC.md#items), [Actions](SPEC.md#actions), [Item detail](SPEC.md#item-detail), [Headers](SPEC.md#headers), [Running a command](SPEC.md#running-a-command), [Detail and Markdown](SPEC.md#detail) and [Built-ins](SPEC.md#built-ins).
