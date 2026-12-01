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
# @spout.item message title markdown
# @spout.item snippet title text
# @spout.item colors title subtitle
# @spout.action message "Show" spout/detail {markdown}
# @spout.action snippet "Copy" spout/copy {text}
# @spout.action colors "Pick a color" example/demo-colors
# The image's path is absolute, because spout/detail, not this command,
# prints the Markdown.
dir=$(pwd)
message='# Hello from Spout!\n\nThis Detail is **Markdown**, with *emphasis*, `code` and [links](https://github.com).\n\n- Lists\n- quotes\n- and images:\n\n![A sunset](<'"$dir"'/data/sunset.png>)\n\n> Every line break is kept,\n> as in a GitHub comment.'
printf 'message\tShow a message\t%s\n' "$message"
printf 'snippet\tCopy "hello" to the clipboard\thello\n'
printf 'colors\tPick a color\tred, green or blue\n'
```

`~/.config/spout/commands/example/demo-colors/main.sh`

```sh
#!/bin/sh
# @spout.item color title
# @spout.action color "Show" spout/detail "You picked {title}."
# @spout.action color "Copy {title}" spout/copy {title}
for c in red green blue; do
  printf 'color\t%s\n' "$c"
done
```

A List whose Items have several actions:

```
example/process-list  ──Quit sleep──▶  example/process-kill
(root)                                 (output toast)
```

`example/process-list/main.sh` (shortened)

```sh
#!/bin/sh
# @spout.root "Kill Process"
# @spout.item process title subtitle keywords accessories pid path
# @spout.action process "Quit {title}" example/process-kill {pid} TERM {title}
# @spout.action process --confirm "Force quit {title}? Unsaved changes are lost." "Force quit {title}" example/process-kill {pid} KILL {title}
# @spout.action process "Copy PID" spout/copy {pid}
# @spout.action process "Copy path" spout/copy {path}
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
kind<TAB>column1<TAB>column2…
```

- `kind` names one of the kinds the producer declares with `@spout.item` (see *Headers*). A kind is a label local to its producer, like a variable name: two producers can both have a kind called `file`, and they have nothing to do with each other. One List can mix several kinds.
- The columns follow, one for each name the kind's declaration lists, in that order.
- A column named after a field (see below) is shown or matched. Any other column is an argument, such as a path or a PID: it is never shown or matched, and actions use it by its name (see *Actions*).
- Inside any column, `\t`, `\n` and `\\` are decoded. Real tabs and newlines cannot appear in a column, so producers must escape or strip them.

| Field | Meaning |
|---|---|
| `title` | Required in every declaration and must not be empty. Shown, matched, and used in the breadcrumb. |
| `subtitle` | Shown dim after the title. Not matched. |
| `keywords` | Words separated by spaces. Matched together with the title, never shown. |
| `accessories` | Shown dim and right-aligned, such as `0.0% CPU · 1 MB`. Not matched. |
| `detail` | Markdown that describes the Item in a pane next to the List (see *Item detail*). Not matched. |

Fields are plain text: ANSI escape sequences are removed, and decoded tabs and newlines are shown as spaces. `detail` is the exception: it keeps its decoded tabs and newlines, and is cut to 8 KB, ending with `…`, when it is longer. An empty field means the Item does not have it.

The output is an error (see *Running a command*) if any line:

- has no tab,
- names a kind the producer does not declare,
- has more or fewer columns than its kind declares, or
- has an empty title.

## Actions

An action is what an Item does: a title, the command it runs and that command's arguments. Each kind declares its actions in order with `@spout.action`, and every Item of that kind gets them:

```sh
# @spout.action <kind> [--confirm <question>] <title> <command> [<arg>…]
```

- The value is split into words like a shell would: words are separated by spaces, `"…"` and `'…'` quote, and a backslash escapes the next character outside single quotes. Nothing is expanded.
- `--confirm <question>` asks `<question>` in an Alert before running the action (see *Alert*), such as `--confirm "Force quit {title}? Unsaved changes are lost."`. It is for actions that cannot be undone. The question is required: the title names the action in the ActionPanel and the key hints, and the question asks about it. `@spout.root` takes the same flag for the root List. Confirmation belongs to the action, not the command: an action that runs a command another List confirms asks only if it is marked `--confirm` itself.
- `<command>` is the full name of a command or a built-in.
- The title, the question and the arguments are templates, filled in from the Item:

| Placeholder | Becomes |
|---|---|
| `{name}` | The Item's column of that name, a field or an argument, such as `{title}` or `{path}`. The kind must declare it. |
| `{{`, `}}` | A literal `{` or `}`. |

An action does not care what its command outputs. If the command is final, it finishes the chain (see *Toast and HUD*). If it prints Items, Spout pushes its List: that is how one List leads to the next.

The first action of a kind is its primary action, run with Enter. The second, if there is one, runs with Ctrl-Enter. Every action is in the Item's ActionPanel, opened with Ctrl-K.

## Item detail

A kind that declares the `detail` field gives each Item a detail: Markdown that describes it in a pane next to the List, like Raycast's `List.Item.Detail`. The pane shows it as a Detail shows a command's output (see *Detail*), images included, so a preview is an image:

```sh
# @spout.item screenshot title subtitle accessories detail path
```

`example/screenshots` prints each screenshot's path as the detail's image, and again as the `path` argument its actions use:

```
screenshot<TAB>Screenshot 2026-11-27 at 14.59.25<TAB>~/screenshots<TAB>221 KB<TAB>![](</Users/me/screenshots/Screenshot 2026-11-27 at 14.59.25.png>)<TAB>/Users/me/screenshots/Screenshot 2026-11-27 at 14.59.25.png
```

- The detail is printed with the Item, so it costs nothing to show and must be cheap to produce. For anything slow or long, the kind declares an action that pushes a Detail instead, which also scrolls.
- The pane shows the detail of the Item under the cursor only, cut at the bottom; it does not scroll. An Item with an empty detail leaves the pane blank.
- `<path>` in angle brackets lets a path contain spaces, as Markdown allows.

## Commands

```
~/.config/spout/commands/
  jane/                     ← an owner: a GitHub account
    gh-repo/
      main.sh               → jane/gh-repo
      README.md             ← its description in the Store, if it has one
      data/…                ← anything else in the folder belongs to the command
    gh-pr/
      main.py               → jane/gh-pr
    README.md               ← files directly in an owner folder are ignored
```

- Every command is named `owner/command`. Both parts use `a-z`, `0-9` and `-` only.
- The owner is a GitHub account, in lowercase: `jane/gh-repo` is the folder `gh-repo/` of the repository `github.com/jane/spout-commands` (see *Sharing commands*). Your own commands go under your GitHub username, and there is no owner for commands that are only local.
- Spout reads commands from two folders: your own in `~/.config/spout/commands/`, laid out as above, and those installed from the Store in `~/.local/share/spout/commands/`, laid out the same way. When both have an owner folder of the same name, yours is used and the installed one is ignored, so an author can work on a clone of their repository.
- A command is a folder, `<owner>/<command>/`. Spout runs the executable file in it named `main`, with any extension or none, so it needs a shebang and the executable bit. A folder with no `main` file, or with more than one, is skipped with a warning.
- Everything else in a command folder belongs to that command, such as data files and helper scripts. A command runs in its folder, so it reads them by relative paths such as `data/emoji.tsv`. Commands do not share files.
- Files directly in an owner folder, and hidden files and folders anywhere, are ignored.
- The `spout` owner is reserved for built-ins, which ship inside the binary (see *Built-ins*). A folder `commands/spout/` is ignored, and Spout warns about it.
- Actions always use full names. `gh-pr` inside `jane/gh-repo` does not resolve to `jane/gh-pr`.

### Headers

Headers are read from the top of the `main` file, the header block. It ends at the first line that is not blank, not a comment (starting with `#`, `//`, `--`, `;`, `/*` or `*`) and does not contain `@spout.`. In the block, any line that contains `@spout.<key>` followed by an optional value is a header. The comment syntax around it does not matter, and a `*/` that ends the line is not part of the value.

| Header | Meaning |
|---|---|
| `@spout.root [--confirm <question>] [<title>]` | Lists the command on the root List, as an Item titled `<title>`, and runs it from there with no arguments. The title defaults to the command name. Its one action is **Open** when the command opens a view and **Run** when it is final. The value is split into words like an `@spout.action` value, so a title with spaces is quoted; the title and the question are plain text, with no placeholders. `--confirm` works as it does there, as in `@spout.root --confirm "Empty the Trash?" "Empty Trash"`. |
| `@spout.keywords <word>…` | Words that find the command on the root List and in the Store, as the `keywords` field finds an Item: matched together with the title, never shown. The value is split into words like an `@spout.action` value. Only valid together with `@spout.root`. |
| `@spout.item <kind> <column>…` | Declares one kind of Item this command prints: its name and the names of its columns, in order. Kind and column names use `a-z`, `0-9` and `-`, and `title` is required. Repeat the header for each kind. Required when the command's output is `list`, and not allowed otherwise. |
| `@spout.action <kind> …` | Declares one action of a kind (see *Actions*). Repeat it for each action, in order. A kind with no actions shows its Items, and Enter does nothing on them. |
| `@spout.output list\|detail\|toast\|hud` | Where Spout shows what the command prints, and so where it goes next. Defaults to `list` (see *Running a command*). |

At startup Spout warns about the following on the root List or, when there are no root commands, in the Detail that says so. The declaration a warning is about is ignored:

- unknown headers, and unknown or repeated `@spout.output` values; an unknown value is treated as `list`,
- `@spout.root` declarations that are malformed, repeated, use an unknown flag, or use `--confirm` without a question or more than once; a malformed one leaves the command off the root List,
- `@spout.keywords` declarations that are repeated, or in a command without `@spout.root`,
- `@spout.item` declarations that are malformed, repeat a kind or a column, or leave out `title`,
- argument columns that no action of their kind uses, which usually means a misspelt field name,
- `@spout.action` declarations that are malformed, name an undeclared kind, use an unknown flag, use `--confirm` without a question or more than once, or use a column their kind does not declare,
- `list` commands that declare no kinds, and commands of any other output that declare some,
- any command an action runs that is not installed.

Together, the `@spout.action` headers form the dependency graph of the installed commands.

## Running a command

Spout runs the command's `main` file in the command's folder, with its arguments, and captures stdout and stderr. Arguments are the only input: root commands get none, every other command gets the arguments its action filled in, and stdin is always `/dev/null`. A path passed as an argument should be absolute, because the command that gets it runs in its own folder. As a result, v1 commands cannot be interactive. The outcome depends on the exit code, what the command prints, and its `@spout.output`. A command whose output is `toast` or `hud` is a *final* command: it finishes the chain with a message instead of opening a view.

| Exit | `@spout.output` | Prints | Result |
|---|---|---|---|
| 0 | `toast`, `hud` | anything | The trimmed stdout is the result message (see *Toast and HUD*). |
| 0 | `detail` | text | A Detail showing stdout as Markdown, without its trailing newlines (see *Detail*). |
| 0 | `detail` | binary data, such as an image | Detail explaining that an image is shown with Markdown, such as `![](/path/to/image.png)`. |
| 0 | `list` | Items only | A List of those Items. |
| 0 | `list` | empty | A List showing the EmptyView "No results". |
| 0 | `list` | any line that is not an Item (see *Items*) | Detail showing the first 10 such lines, each with its line number and the reason it is not an Item. |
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

- Spout keeps a navigation stack. The first view is the root List: an Item for every `@spout.root` command, with the title its `@spout.root` declares, the keywords its `@spout.keywords` declares, and one action, Open or Run. A root command that is final runs straight from it, as Raycast runs commands from root search: `example/lock-screen` locks the screen on Enter.
- Running an action whose command prints Items, or shows a Detail, pushes the result. The Item's title is added to the breadcrumb.
- **Esc** pops back to the previous view and shows it exactly as it was: the same search text, cursor and scroll position. Spout does not re-run the previous command, because nothing has happened since it ran.
- After a `toast` command, Spout does re-run the List the action was run from, because the action has probably changed it. The search text stays. The cursor stays on the same Item, found by its kind and argument columns, or else by its title and subtitle, because the action may have changed its kind, as installing a command does in the Store. If neither finds it, the cursor stays at the same position.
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

When any Item of a List has a detail and the window is at least 72 columns wide, the List shares the screen with the detail pane, as Raycast's List does when it shows details. The search bar keeps the full width. Below it, the Items take the left half of the width, without their accessories; a rule separates them from the pane, which takes the rest. The pane shows the detail of the Item under the cursor, as a Detail would at the pane's width, at most 80 columns as in a Detail, cut at the bottom (see *Item detail*). A narrower window shows no pane.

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

Full-screen text, which scrolls. The output of a `@spout.output detail` command, such as `spout/detail`, is Markdown. Errors, and the message about missing root commands, are plain text, so that output quoted in them is shown as it is.

Markdown is GitHub's: headings, emphasis, lists, quotes, code, tables and links, rendered for the terminal and wrapped to the Detail's width, at most 80 columns, which keeps lines readable on a wide screen. As in a GitHub comment, every line break is kept, so text that was not written as Markdown keeps its lines.

An image, `![alt](destination)`, is drawn where it appears, as a block of its own: the text before and after it on the same line moves to lines of its own. In a table cell, which is one line high, its alt text stands in for it.

- The destination is a local file, as a path or a `file:` URL, or a `data:` URI. Spout reads PNG, JPEG and GIF.
- A relative path starts from the folder of the command that printed the Markdown, so a command shows its own images as `![](data/logo.png)`. Markdown that a command passes to another as an argument, as `example/demo` passes it to `spout/detail`, is printed by the other command, so its images need absolute paths.
- An image is drawn at its own size, one image pixel to a screen pixel, as the terminal reports its cell size. An image wider than the text, which is at most 80 columns, or taller than the screen or pane, shrinks to fit, keeping its proportions. A smaller image is never enlarged.
- Spout reads the images on screen in the background, one at a time; an image takes no room until it is read. It keeps the last 32 it showed.
- An image that cannot be read, or another kind of URL, is named by its alt text or file name, with the reason, in place of the image.

How the image is drawn depends on the terminal:

- **Terminals with the kitty graphics protocol** draw the image themselves, at full resolution. At startup Spout asks the terminal whether it has the protocol. If the terminal answers, Spout sends it each image the first time the image is on screen, as a PNG at most 1280 pixels on its longer side. Spout then draws the image with the protocol's Unicode placeholder cells, which the terminal fills with the image. Each image is sent once, and a resize only moves it. Spout frees an image when it lets go of it, and all of them when it exits. This needs 256 colours or more, because a placeholder carries its image's ID as a colour. Kitty, Ghostty, and terminals built on Ghostty, such as Rex, have the protocol; tmux does not pass it through.
- **Any other terminal** gets half blocks, in the same cells. Each cell is a `▀` whose two colours are two pixels, one above the other, so it works in any terminal that shows 24-bit or 256 colours. Transparent pixels are blended with black on a dark background and white on a light one. Without colour, a line such as `Image, 2922 × 1392` stands in for the image.

| Key | Does |
|---|---|
| ↑, ↓, PgUp, PgDn, Space | Scroll |
| Enter | Close Spout, like a `hud` command. A Detail has no actions, so there is nothing else for Enter to do. Exits with status 0, or 1 for an error. |
| Esc | Pop |

### Alert

Shown over the List before an action marked `--confirm` runs, whether from the List or the ActionPanel, and on the root List before a `@spout.root --confirm` command runs. It asks the question `--confirm` declares, such as "Force quit sleep? Unsaved changes are lost.", above two keys: Enter, named by the action's title, such as "↵ Force quit sleep", and "esc Cancel". On the root List, Enter is named Open or Run, the root Item's action. Enter runs the action; Esc goes back to the List.

### Toast

A message shown in place of the breadcrumb for about 3 seconds. It is how a `toast` command's message appears.

## Built-ins

Built-ins are the commands of the `spout` owner. They are part of Spout itself, written in Go and compiled into the `spout` binary, so they are not a model for writing commands: a command is a folder with a `main` file. Everywhere else a built-in behaves like a command. It declares a header block, which Spout checks at startup with the others, takes arguments and has an outcome, so actions name it as they name any command. A built-in has no folder of its own, so it runs in Spout's working directory.

Actions use these:

| Command | Does | Header |
|---|---|---|
| `spout/open <target>` | Opens a file, app or URL with `open` on macOS or `xdg-open` on Linux. | `@spout.output hud` |
| `spout/copy <text>` | Copies the text with `pbcopy`, `wl-copy` or `xclip`, falling back to OSC 52. Its message is "Copied to the clipboard". | `@spout.output hud` |
| `spout/copy-file <path>` | Copies a file. Images (PNG, JPEG, GIF, TIFF on macOS; on Linux, images recognised by their content, such as PNG, JPEG, GIF and WebP) are copied as image data, so they paste into chats and editors; other files are copied as a file. Uses AppleScript on macOS and `wl-copy` or `xclip` on Linux. Its message is "Copied to the clipboard". | `@spout.output hud` |
| `spout/reveal <path>` | Shows a file or folder selected in the file manager: `open -R` on macOS, the `org.freedesktop.FileManager1` D-Bus interface on Linux, falling back to opening the folder that holds it. | `@spout.output hud` |
| `spout/detail <text>…` | Shows its arguments, one per line, in a Detail. They are Markdown, like any Detail. | `@spout.output detail` |

The Store's own commands, such as `spout/store`, are built-ins too (see *The Store*). Their arguments belong to the Store, so other commands' actions do not use them.

The root List is not a command. Spout builds it from the root commands it found.

## Sharing commands

Commands are shared from their authors' GitHub accounts, and their code stays there. Spout's own repository holds an index of them, never their code.

### Publishing

An owner publishes their commands in one public repository, `github.com/<owner>/spout-commands`, laid out as an owner folder: a folder for each command at its root. Files at its root, such as its own `README.md`, are ignored like any file directly in an owner folder. Pushing to the default branch publishes the commands.

An author works in a clone of the repository at `~/.config/spout/commands/<owner>/`, so Spout runs the commands they are about to push. Commands they keep to themselves stay in the clone untracked, for example listed in `.git/info/exclude`.

A `README.md` in a command's folder describes the command in the Store. It is optional, and belongs to the command like anything else in its folder.

### Installing

Installing a root command installs every command it reaches through `@spout.action`, other owners' commands included. Root commands it brings along are on the root List like the one picked. Uninstalling a root command removes it and the commands no other installed root command reaches.

- Spout downloads an owner's repository as the archive GitHub serves, `codeload.github.com/<owner>/spout-commands/tar.gz/<ref>`, where `<ref>` is a commit or `HEAD`, and keeps only the folders it installs. An archive of `HEAD` names its commit in its header. Spout needs neither `git` nor a token, and refuses an archive larger than 50 MB.
- An owner's installed commands all come from one commit. Installing from an owner for the first time takes the head of its repository's default branch. Installing more of its commands keeps the commit it is locked at; only an update moves it.
- Spout reads an owner's head from the owner's own repository, never from the index, because GitHub also serves a commit pushed to a fork under the original repository's name.
- Installed commands go in `~/.local/share/spout/commands/`. A command whose owner folder you have in `~/.config/spout/commands/` is not installed, because the installed copy would be ignored; Spout says why instead.
- Only public repositories on GitHub can be installed.

### The lockfile

`~/.config/spout/installed` records what is installed, so it can be kept with your dotfiles. Its lines are tab-separated:

```
owner<TAB>jane<TAB>9ab03d7…<TAB>123456789
root<TAB>jane/gh-repo
```

- An `owner` line locks an owner at a commit and records the numeric ID of its repository. Spout refuses to install or update from a repository whose ID has changed, as it would after the account was deleted and its name taken by someone else.
- A `root` line is a root command you installed.
- An owner with an `owner` line is allowed: installing more of its commands, or updating it, asks nothing. When its last command is uninstalled, its line is removed, and installing from it again asks again (see *Allowing owners*).
- The file can be edited by hand. A `root` line added by hand is a missing command, which the Store installs with the others.

At startup Spout compares the lockfile with the installed commands, without using the network. When the lockfile lists commands that are not installed, as on a new machine, Spout warns on the root List, and the Store offers to install them.

### The Store

The Store is the built-in root command `spout/store`, titled "Store", with the keywords `install update uninstall commands`. It is a List. Each time it opens, it fetches the index (see *The index*) and reads the head of every installed owner's repository, so an update shows as soon as it is pushed. Its Items, in order:

| Item | Listed when | Actions |
|---|---|---|
| Install N missing commands | The lockfile lists commands that are not installed. | Install |
| Update N commands | An installed owner's repository has a newer head. | Update |
| A root command that is not installed | It is in the index. | Install, Open on GitHub, Copy name |
| An installed root command | It is in the lockfile, so these are listed even offline. | Uninstall, Open on GitHub, then Update and View changes on GitHub when it has an update, and Copy name |

- A command's Item has its `@spout.root` title. Its subtitle is `owner/command`, which is also matched, with its `@spout.keywords`. Its accessories are `installed` or `update available` once it is installed, and its repository's stars otherwise. `installed` and `update` are matched too, so typing them lists those commands. Its detail is its `README.md`, whose images show as their alt text, because Spout has none of the files they point to.
- Commands are in the index's order, by stars, and keep their place when they are installed or uninstalled. Installed commands the index does not list come after them. So Enter and Ctrl-Enter act on every installed command alike, and the cursor stays on a command once it is installed.
- When the index cannot be fetched, the installed commands are listed, and one Item, with no actions, says so.
- Install, Update and Uninstall are `toast` actions. Spout loads the commands again, so the root List has the change at once, and the Store runs again under the Toast, such as "Installed Gh Repo".
- Uninstall asks first, as "Uninstall Gh Repo?". Install and Update ask only when they bring in code from an owner you have not allowed (see *Allowing owners*).
- Update takes an owner to the head of its repository, so it updates every installed command of that owner. A root command that is gone from the head is uninstalled, and the Toast says so. Nothing is updated until you ask, and Spout never checks for updates at startup.

### Allowing owners

Installed commands run as you, and nobody reviews them, so Spout asks before it installs code from an owner you have not allowed yet, such as "Allow commands from jane?". Allowing is per owner and recorded in the lockfile, so installing more of an owner's commands, or updating them, asks nothing.

- The Store learns from the index which owners a command brings in, because the index lists every command a root command reaches. An update can bring in an owner too, when a command's new version runs another owner's command, and Update then asks the same way.
- The index can be a day behind. An Install or Update that turns out to need an owner the Store did not ask about stops and says so, rather than install that owner's code.

### The index

The Store lists what the index lists. A workflow in Spout's repository builds the index every day, and can be run by hand:

- It finds the repositories on GitHub named exactly `spout-commands`, except those on a denylist kept in Spout's repository. A command is listed by being pushed: there is nothing to submit.
- It reads their headers with Spout's own code, built from the same commit.
- It lists each root command that loads without a startup warning, together with every command it reaches. The commands it leaves out, and why, are in a report published next to the index, so authors can see what to fix.
- It publishes `index.json`, which states the version of its format, and the report on the `index` branch of Spout's repository, as one commit that replaces the last. Spout reads the index from `raw.githubusercontent.com`. The index holds what the Store shows and the head of each repository: titles, keywords, READMEs and stars, never code.

## Implementation

- Written in Go, built as a single binary called `spout`, and released under the MIT license.
- The UI uses Bubble Tea and Lip Gloss, and Glamour for Markdown; matching uses `github.com/sahilm/fuzzy`.
- Reads your commands from `$XDG_CONFIG_HOME/spout/commands/` and installed ones from `$XDG_DATA_HOME/spout/commands/`, which default to `~/.config/spout/commands/` and `~/.local/share/spout/commands/`. The lockfile is `$XDG_CONFIG_HOME/spout/installed`.
- Built-ins are Go code compiled into the binary, without cgo. Where the platform needs them, they run its tools, such as `pbcopy`, `osascript`, `wl-copy`, `xdg-open` and `dbus-send`.
- The Store's index is built by `cmd/spout-index`, which `.github/workflows/index.yml` runs every day and force-pushes to this repository's `index` branch. The denylist is `index/denylist.txt`. The index's URL is compiled into the binary.

## Parked

These are deliberately out of v1. Each can be added later without breaking existing commands:

- **List modes:**
  - Skipping the List for a single Item, for example with a `!command` prefix. This is why `!` is not allowed in names.
  - A live List that re-runs its producer on every keypress, with a debounce. The calculator needs this. It is also how a producer would match fields other than the title and keywords.
- **Action shortcuts:** keys for actions past the second, like Raycast's `shortcut`, as another `@spout.action` flag.
- **Per-Item actions:** hiding some of a kind's actions on one Item. Today a producer declares a second kind instead.
- **Item detail:** metadata rows below the Markdown, like Raycast's `List.Item.Detail.Metadata`; scrolling the pane; a key that hides it.
- **Terminal graphics:** the iTerm2 and Sixel image protocols, and the kitty protocol through tmux.
- **Glamour's own images:** once a Glamour release includes its image support (charmbracelet/glamour#598), drawing images with its kitty placeholder mode instead of Spout's own code. That mode has no half-block fallback, so it would mean dropping images in terminals without the kitty protocol, and rendering documents off the UI goroutine, as Glamour decodes images while it renders.
- **Sections:** headings that group the Items of a List.
- **Real columns:** several accessories, each aligned as its own column.
- **Icons.**
- **Remote images** in Markdown, by `http` or `https` URL.
- **Typed arguments**, declared in `@spout.item` and checked by Spout.
- **Distribution:** git hosts other than GitHub, which need a way to map an owner to a URL; private repositories, which need a token; and a `spout://install/…` URL, so a web page can install a command with one click in the macOS app.
- **Root List settings:** turning root commands on and off with checkboxes, kept in a settings file apart from the lockfile.
- **Short names and aliases**, such as `gh-pr` when only one owner has it.
- **External tools** such as `gh` or `qalc`, and the platforms a command runs on, declared and checked before running. The Store would then hide the commands that cannot run.
- **Caching and generated data**, together with the images Spout reads for Markdown: today it keeps the 32 it showed last in memory, and reads an image again once it has let go of it.
- **Root List:** showing a command's Items directly on the root List, for example apps.
- **Live subtitles on the root List:** a root command's subtitle showing current state, such as "currently on" for Toggle Dark Mode. Spout would have to run code to build the root List, which today it builds from headers alone.
- **Interactive commands:** an `@spout.tty` header that hands the terminal to the command uncaptured, so it can prompt or run `ssh`/`vim`. Such a command still gets its input through arguments.
- **Clipboard history.**
- **The macOS app:** SwiftTerm terminal view, global hotkey and floating panel. It starts `spout` through the user's login shell so `PATH` matches their terminal.
