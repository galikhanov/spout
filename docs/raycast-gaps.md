# Gaps found by recreating Raycast features

Three popular Raycast features were rebuilt as Spout commands in `examples/commands/example/`. This was written while Spout still used fzf, so it uses the command and header names of that time (`spout/copy`, `spout/show`, `spout/confirm`, `@spout.items`, `@spout.menu`). The gaps that needed a custom picker are resolved in [custom-picker.md](custom-picker.md).

| Plugin | Raycast original | Chain |
|---|---|---|
| `process-*` | Kill Process extension | `example/process-list` → `example/process-actions` → `example/process-kill` or `spout/copy` |
| `system*` | System commands (built in) | `example/system` → `example/system-run` |
| `emoji` | Search Emoji & Symbols (built in) | `example/emoji` → `spout/copy` |

All three work with the current spec. Kill Process was checked end to end: it found a dummy `sleep` by PID and killed it. The System and Emoji lists were checked, but the system actions themselves were not run, so they would not change this Mac's settings.

What worked well:

- **The action list as a chain step.** The equivalent of Raycast's ⌘K action panel (Quit, Force quit, Copy PID, Copy path) is just a command that prints items. It needs no extra concept.
- **State shown in the display text.** The System list shows "Toggle Dark Mode — currently off". The producer reads the state when it builds the list.
- **Large static lists.** 1,741 emoji and 660 processes open and filter instantly.

## Gaps

Listed roughly by how much each one hurt.

### 1. No way to control what is searchable

fzf matches the whole display text.

- In Kill Process, the dim `pid 123 · 4.2% CPU · 30 MB` suffix is searchable. Matching by PID is handy, but typing `1` matches every CPU figure that contains a 1.
- In Emoji, Raycast also matches keywords such as `+1`, `lol` and `ship`. In Spout, keywords could only be added by putting them in the visible text.

**Possible fix:** an optional field that is searchable but not shown, or a header that maps to fzf's `--nth`.

**Moved** to [custom-picker.md](custom-picker.md), item 1. The keywords field is designed together with the picker that matches against it.

### 2. The breadcrumb repeats the whole display text

After picking a process, the header reads `spout › Kill Process › sleep  pid 68453 · 0.0% CPU · 1 MB`.

**Possible fix:** a short title per item, or use the display text only up to the first ANSI dim sequence or double space.

**Moved** to [custom-picker.md](custom-picker.md), item 11. Rows with a title and a subtitle give the breadcrumb its short title.

### 3. Lists go stale, with no refresh

Spout does not re-run a command when you go back, which the spec does on purpose. But after killing a process, going back would still list it, and there is no key to re-run the producer.

**Possible fix:** a refresh key, for example Ctrl-R through fzf `--bind`, or re-running steps that opt in with a header.

**Parked.** Gap 4 covers the worst case: a list is re-run after an action with `@spout.final return`. A list that changes on its own, such as a new process starting, still only updates when it is opened again.

### 4. A final command always exits Spout, without feedback

- Raycast keeps the Kill Process list open so you can kill several processes in a row. Spout exits after each one.
- Toggling Dark Mode or emptying the Trash gives no confirmation. Raycast shows a short notification (a "HUD"). A final command cannot print a message, and `spout/show` would wait for a key press.

**Decided and implemented** (see SPEC.md): the final command chooses what happens next, Raycast-style, through a value on its header. The value is fixed for each command. Producers that are menus about one item, like an action panel, say so with their own header.

```sh
#!/bin/sh
# example/process-actions/main.sh: a menu about one process
# @spout.menu
```

```sh
#!/bin/sh
# example/process-kill/main.sh
# @spout.final return
kill -s "$2" "$1" || exit 1
echo "Quit $3 ($1)"
```

| Header | CLI | macOS app |
|---|---|---|
| `@spout.final` or `@spout.final hide` | Prints the message and exits with 0. | Hides the window and shows the message as a HUD. The next open starts at the root screen. |
| `@spout.final return` | Goes back to the list the item was picked from, skipping menu steps, then re-runs and re-shows it. | Same. |

| Header on a producer | Meaning |
|---|---|
| `@spout.menu` | Its list is a menu about one item. `return` skips its step, because that item has probably changed or gone. |

- The command's stdout, trimmed, is its result message. When Spout stays visible, it shows the message as a toast. In the CLI that is a line in fzf's footer until the custom picker can show a real one.
- `return` lands on the nearest list below that isn't a menu. Kill picked from the action panel skips the panel and lands on the process list. The same `example/process-kill` picked straight from a list lands on that list. A Toggle Dark Mode command with `return` would land on the System list.
- A non-zero exit still shows the error screen.
- A list returned to after an action is re-run, because the action probably changed it. Esc still doesn't re-run, because nothing happened. This also covers the worst case of gap 3.
- In the CLI, `hide` is an exit because the macOS app runs the CLI in a terminal view, and the CLI exiting is how the app learns to hide the window.
- Marking menus may pay off elsewhere: the macOS app could draw menus as an overlay, like Raycast's ⌘K panel, and a `spout/confirm` step (gap 5) would count as a menu.

### 5. No confirmation for destructive actions

Force quit, Empty Trash and Sleep each run on a single Enter.

**Workaround today:** a plugin can add its own "Are you sure?" step as another list with one item.

**Possible fix:** a built-in such as `spout/confirm <command> <args…>` that would make this one line. It relates to the parked "skip the picker" question.

**Implemented** (see SPEC.md): `spout/confirm <command> <args…>` shows one item, "Yes, continue", with the hint "esc cancel". It counts as a menu, so after Force quit, `@spout.final return` skips both the confirmation and the action panel. The producer lists both `spout/confirm` and the confirmed command in `@spout.items`. Force quit and Empty Trash use it in the examples.

### 6. Every feature sits one level down from the main list

Raycast users type `lock` + Enter, or `kill` + the process name. In Spout, you first choose "System" and then "Lock Screen".

This is the parked "items in the main list" idea. These plugins show it matters most for single actions such as Lock Screen and Sleep. A start command that is itself final would cover part of it today, but it would mean one file per action.

### 7. Plugin data files have to be hidden, and plugins have no structure

Any file in `commands/` is treated as a command, so a non-executable data file triggers a "not executable" warning. The emoji data lived in a hidden `.data/` folder only because hidden paths were skipped.

**Decided and implemented** (see SPEC.md): every command is named `owner/command` and lives in its own folder, and producers declare which commands their items name.

#### Names and layout

```
~/.config/spout/commands/
  jane/                     ← an owner, usually a GitHub username
    gh-repo/
      main.sh               → jane/gh-repo
      data/…                ← anything else in the folder belongs to the command
    gh-pr/
      main.sh               → jane/gh-pr
    README.md               ← files directly in an owner folder are ignored
  example/                  ← the owner of the examples in this repo
    demo/main.sh            → example/demo
```

- A name is always `owner/command`. Both parts use `a-z`, `0-9` and `-`. There are no top-level commands and no plugin level: an owner groups commands, and a prefix such as `gh-` groups them visually.
- A command is a folder. Its entry is the executable file named `main`, with any extension (`main.sh`, `main.py`, `main`). Its headers live in that file.
- Commands do not share files. A helper two commands need is copied into each folder, or becomes a command of its own.
- The `spout` owner is reserved for built-ins: `spout/open`, `spout/copy`, `spout/show`.

#### Declaring what items name

```sh
#!/bin/sh
# jane/gh-repo/main.sh
# @spout.start
# @spout.items jane/gh-pr
```

```sh
#!/bin/sh
# jane/gh-pr/main.sh
# @spout.items spout/open
```

- `@spout.items` lists the commands that this producer's own items may name. Commands those commands use are declared in their own files, not repeated here.
- Spout enforces it: an item naming a command that is not listed is an error, like a non-item line. This keeps the lists true.
- The lists form the dependency graph, so Spout can check for missing commands without running anything, and the store can install a start command together with everything it reaches. A `@spout.preview` command counts as a dependency too.
- Final commands print no items, so they have no list.

#### Distribution, for later

- The store lists start commands only. Installing one installs the commands it reaches through `@spout.items`. Uninstalling removes it, plus the commands no other installed start command reaches.
- Versions are per owner source, a commit or tag of the owner's repository. Every command installed from one owner comes from the same version, so two start commands can never need different versions of the same command.

#### Parked

- Short names, such as `gh-pr` when only one owner has it, and aliases.
- Item types that are not command names, such as `file` with several consumers.
- External tools such as `gh` or `qalc`, declared and checked before running.
- Caching and generated data. No solution yet.

### 8. Copy only, no paste (macOS app)

Raycast's emoji picker pastes straight into the app you were using. A CLI can only copy.

**Possible fix:** the future macOS app remembers which app was in front, then offers a `spout/paste` built-in that brings that app back and sends ⌘V.

### 9. Smaller things

- **No icons.** Raycast shows app and process icons. This is the parked Kitty-graphics idea.
- **No column alignment.** Producers have to pad text themselves to line up PID and CPU.
- **Partial emoji data.** Python's `unicodedata` gives no flags, skin tones, family groups or other multi-code-point emoji. It also includes some symbols that aren't emoji, such as `🖒 reversed thumbs up sign`. A proper source is the Unicode `emoji-test.txt` file.
- **"Lock Screen" is approximate.** It uses `pmset displaysleepnow`, which only locks if the Mac requires a password immediately. A real lock needs the Ctrl-⌘-Q shortcut through Accessibility permission.
- **macOS permission prompts.** `osascript` actions that control Finder or System Events will trigger macOS permission prompts, which are attributed to whichever terminal or app runs Spout. This is expected but was not tested here. The future app will need the matching privacy usage descriptions.

### 10. No previews

fzf can show a preview pane for the highlighted item (`--preview`), but an item has no way to say what its preview is. Kill Process could show the full command line and memory use, and a file list could show the file's contents.

**Possible fix:** a preview command per producer (a header) or per item (a field), run with the highlighted item's arguments.

**Tried in the Demo:** a provisional `@spout.preview <command>` header on a producer. For the highlighted item, Spout runs that command with the item's command name followed by its arguments, and shows its stdout in fzf's preview pane. `example/demo` uses `example/demo-preview`. Passing the command name lets one preview describe a mixed list, such as an action panel. It is in SPEC.md as provisional.

**Moved** to [custom-picker.md](custom-picker.md), item 10. The provisional header stays until the picker is built, and the final design is decided then.
