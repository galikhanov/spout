# What a custom picker would solve

Spout used fzf as its picker. These are the things fzf could not do, or could only approximate, collected so they could be weighed together when deciding whether to replace fzf with Spout's own picker. The decision was to replace it, and the Status column records what became of each need. SPEC.md describes the result.

| # | Need | Why fzf falls short | Source | Status |
|---|---|---|---|---|
| 1 | **Hidden searchable keywords**, and a choice of which fields are matched | `--nth` only applies to displayed fields, so nothing searchable can stay hidden. The item format also had no place for keywords. | Gap 1 (Emoji keywords, PID suffix in Kill Process) | Done: a `keywords` field. Matching uses the title and keywords, as Raycast does; other matching waits for the live List. |
| 2 | **Restoring the query and cursor** when a list is shown again | Every step is a new fzf process. `--query` and `--bind 'start:pos(N)'` can approximate it, but Spout would have to track both for each step. | Gap 4 (killing several processes in a row) | Done. Pop restores the exact state; after `return`, the cursor follows its Item by command and arguments. |
| 3 | **Toasts while a list stays open** | fzf can only show a fixed footer, set when it starts, so the message stays until the screen changes instead of fading. | Gap 4 (result messages) | Done: a Toast that fades after about 3 seconds. |
| 4 | **Seamless transitions between steps** | Each step starts and stops fzf, and text screens are drawn separately, so the screen flashes in between. | Styling discussion | Done: one Bubble Tea program draws every view. |
| 5 | **Aligned and right-aligned columns** | Producers have to pad text themselves, and right alignment depends on the window width. | Gap 9 (PID and CPU in Kill Process) | Partly: one right-aligned `accessories` field. Real columns are parked. |
| 6 | **Section headings** inside a list | Not supported. | Styling discussion | Parked. |
| 7 | **Rows taller than one line**, such as a title with a subtitle | Not supported. | Styling discussion | Dropped: the subtitle is shown on the same line, which covers the need. |
| 8 | **Icons** | Not supported. It would need Kitty graphics or a similar protocol. | Gap 9 | Parked. |
| 9 | **Full control over the look** | fzf's styling options (borders, labels, colors, pointer) cover a lot, but layout stays fzf's own. | Goal of a "stunning" terminal UI | Done: no outer frame, the search bar first, and the breadcrumb, spinner and Toast in a bottom bar (SPEC.md, *UI*). |
| 10 | **Previews**: final design | fzf's `--preview` works, and a provisional `@spout.preview` header used it. | Gap 10 | Parked as Item detail. The provisional header was removed. |
| 11 | **A short title for the breadcrumb** | The breadcrumb repeated the whole display text, such as `sleep  pid 68453 · 0.0% CPU · 1 MB`. | Gap 2 | Done: the breadcrumb uses the `title` field. |

## Decisions that came with it

- **Item format.** A producer declares each kind of Item it prints with `@spout.item <command> <field>…`. A line is the command, the declared fields in order, then the arguments. A producer can print several kinds of Item, which ActionPanels and Alerts need.
- **Plain-text fields.** Spout styles every field itself, so ANSI is removed from fields.
- **Raycast's names** for UI elements and built-ins: List, Item, Detail, Alert, ActionPanel, Toast; `spout/detail`, `spout/confirm-alert`, `spout/copy-to-clipboard`, `@spout.actions`.
- **No fzf configuration.** `FZF_DEFAULT_OPTS` is not read; the List copies fzf's default keys instead.
- **Matching** uses `sahilm/fuzzy`. Every space-separated word of the search text must match, so `sleep 684` finds a process by name and PID.
