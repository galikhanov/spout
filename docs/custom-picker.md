# What a custom picker would solve

Spout uses fzf as its picker. These are the things fzf can't do, or can only approximate. They are collected here so they can be weighed together when deciding whether to replace fzf with Spout's own picker.

Some of them also need a change to the item format or headers. Those are designed together with the picker, so the work is not done twice.

| # | Need | Why fzf falls short | Source |
|---|---|---|---|
| 1 | **Hidden searchable keywords**, and a choice of which fields are matched | `--nth` only applies to displayed fields, so nothing searchable can stay hidden. The item format also has no place for keywords yet. | Gap 1 (Emoji keywords, PID suffix in Kill Process) |
| 2 | **Restoring the query and cursor** when a list is shown again | Every step is a new fzf process. `--query` and `--bind 'start:pos(N)'` can approximate it, but Spout would have to track both for each step. | Gap 4 (killing several processes in a row) |
| 3 | **Toasts while a list stays open** | fzf can only show a fixed footer, set when it starts, so the message stays until the screen changes instead of fading. | Gap 4 (result messages) |
| 4 | **Seamless transitions between steps** | Each step starts and stops fzf, and text screens are drawn separately, so the screen flashes in between. | Styling discussion |
| 5 | **Aligned and right-aligned columns** | Producers have to pad text themselves, and right alignment depends on the window width. | Gap 9 (PID and CPU in Kill Process) |
| 6 | **Section headings** inside a list | Not supported. | Styling discussion |
| 7 | **Rows taller than one line**, such as a title with a subtitle | Not supported. | Styling discussion |
| 8 | **Icons** | Not supported. It would need Kitty graphics or a similar protocol. | Gap 9 |
| 9 | **Full control over the look** | fzf's styling options (borders, labels, colors, pointer) cover a lot, but layout stays fzf's own. | Goal of a "stunning" terminal UI |
| 10 | **Previews**: final design | fzf's `--preview` works, and a provisional `@spout.preview` header uses it. Whether a preview belongs to the producer or to each item, and how the pane is laid out, is decided with the picker. | Gap 10 |
| 11 | **A short title for the breadcrumb** | The breadcrumb repeats the whole display text, such as `sleep  pid 68453 · 0.0% CPU · 1 MB`. Items with a title and a subtitle (item 7) would let it show only the title. | Gap 2 |
