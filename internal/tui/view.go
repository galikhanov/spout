package tui

import (
	"path"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"spout/internal/spout"
)

// The layout has no outer frame, because the macOS app's window will be the
// frame. Every view ends with a rule and the bottom bar; a List starts with
// the search bar and a rule.
const (
	maxWarningLines = 5
	// maxDocWidth keeps a Detail and the detail pane at a readable measure,
	// their images included.
	maxDocWidth = 80
	// listChrome and detailChrome count the lines a List and a Detail use
	// for anything but Items or text.
	listChrome   = 4
	detailChrome = 3
	// minPaneWidth is the narrowest window that shows a List's detail pane.
	minPaneWidth = 72
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (m *Model) View() tea.View {
	th := newTheme(m.dark, m.profile)
	t := m.top()
	var lines []string
	var cursor *tea.Cursor

	if l := t.list; l != nil {
		covered := l.overlay != nil
		search, x := m.searchBar(th, l)
		lines = append(lines, search, m.rule(th))
		if m.showsPane(t) {
			lines = append(lines, m.splitLines(th, l, covered)...)
		} else {
			lines = append(lines, m.listLines(th, l, covered, m.width, true)...)
		}
		if !covered && m.run == nil {
			cursor = tea.NewCursor(x, 0)
			cursor.Shape = tea.CursorBar
		}
	} else {
		lines = append(lines, "")
		lines = append(lines, m.detailView(th, t.detail)...)
	}
	lines = fillLines(lines, m.height-2)
	lines = append(lines, m.rule(th), m.bottomBar(th, t))

	out := strings.Join(lines, "\n")
	if t.list != nil {
		switch o := t.list.overlay.(type) {
		case *alert:
			box := m.alertDialog(th, t, o)
			out = drawOver(out, m.height, box, (m.width-width(box))/2, (m.height-lipgloss.Height(box))/2)
		case *actionPanel:
			box := m.panelDialog(th, o)
			x := m.width - width(box) - m.margin()
			if m.width < narrowPanel {
				x = (m.width - width(box)) / 2
			}
			out = drawOver(out, m.height, box, x, m.height-2-lipgloss.Height(box))
		}
	}
	v := tea.NewView(out)
	v.AltScreen = true
	v.Cursor = cursor
	return v
}

func (m *Model) margin() int {
	if m.width < 56 {
		return 1
	}
	return 2
}

func (m *Model) rule(th theme) string {
	return fg(th.subtle).Render(strings.Repeat("─", max(0, m.width)))
}

func fillLines(lines []string, n int) []string {
	for len(lines) < n {
		lines = append(lines, "")
	}
	return lines[:max(0, n)]
}

// breadcrumb is the titles of the Items picked so far, as plain text.
func (m *Model) breadcrumb() string {
	return strings.Join(m.crumbs(), " › ")
}

func (m *Model) crumbs() []string {
	out := make([]string, len(m.stack))
	for i, s := range m.stack {
		out[i] = m.clean(s.title)
	}
	if l := m.top().list; l != nil && l.overlay != nil {
		out = append(out, m.clean(l.overlay.about().Title))
	}
	return out
}

// question turns an Alert's title, such as "Force quit sleep", into a question.
func question(title string) string {
	if strings.HasSuffix(title, "?") || strings.HasSuffix(title, ".") || strings.HasSuffix(title, "!") {
		return title
	}
	return title + "?"
}

// searchBar draws the search bar of List l and returns the column of the
// text cursor. When the text is wider than the bar, it scrolls to keep the
// cursor in view.
func (m *Model) searchBar(th theme, l *listState) (string, int) {
	mx := m.margin()
	prompt := fg(th.accent).Bold(true).Render("❯ ")
	count := fg(th.muted).Render(m.count(l))
	room := m.width - 2*mx - width(prompt)
	if count != "" {
		room -= width(count) + 2
	}
	room = max(1, room)

	value, pos := l.search.Value(), l.search.Position()
	var text string
	cx := 0
	if value == "" {
		text = fg(th.muted).Render("Search…")
	} else {
		runes := []rune(value)
		pos = min(pos, len(runes))
		full := m.clean(value)
		cx = width(m.clean(string(runes[:pos])))
		start := max(0, cx-room+1)
		text = lipgloss.NewStyle().Bold(true).Render(ansi.Cut(full, start, start+room))
		cx -= start
	}
	line := strings.Repeat(" ", mx) + spread(prompt+text, count, m.width-2*mx, lipgloss.NewStyle())
	return line, mx + width(prompt) + cx
}

// count is the number of Items List l shows, against the search bar.
func (m *Model) count(l *listState) string {
	switch {
	case len(l.items) == 0:
		return ""
	case len(l.matches) == len(l.items) && len(l.items) == 1:
		return "1 item"
	case len(l.matches) == len(l.items):
		return strconv.Itoa(len(l.items)) + " items"
	}
	return strconv.Itoa(len(l.matches)) + " of " + strconv.Itoa(len(l.items))
}

// warnings are the startup warnings, shown on the root List only.
func (m *Model) warnings() []string {
	if len(m.stack) != 1 || len(m.startWarnings) == 0 {
		return nil
	}
	if len(m.startWarnings) <= maxWarningLines {
		return m.startWarnings
	}
	out := append([]string{}, m.startWarnings[:maxWarningLines-1]...)
	return append(out, "and "+strconv.Itoa(len(m.startWarnings)-maxWarningLines+1)+" more warnings")
}

// listRows is how many Items fit on screen.
func (m *Model) listRows() int {
	return max(1, m.height-listChrome-len(m.warnings()))
}

// showsPane reports whether step t is a List with a detail pane, which needs
// an Item with a detail and room for both.
func (m *Model) showsPane(t *step) bool {
	return t.list != nil && t.list.hasDetail && m.width >= minPaneWidth
}

// paneSplit is the width of the List beside a detail pane, half the
// window; the pane takes the rest but one column, for the rule between them.
func (m *Model) paneSplit() int { return m.width / 2 }

// splitLines draws List l on the left and the detail of the Item under its
// cursor on the right, as Raycast's List.Item.Detail does. Accessories make
// way for the pane.
func (m *Model) splitLines(th theme, l *listState, dimmed bool) []string {
	lw := m.paneSplit()
	rows := max(0, m.height-listChrome)
	left := fillLines(m.listLines(th, l, dimmed, lw, false), rows)
	right := fillLines(m.paneLines(th, l, dimmed), rows)
	sep := fg(th.subtle).Render("│")
	out := make([]string, rows)
	for i := range out {
		out[i] = fit(left[i], lw, lipgloss.NewStyle()) + ansi.ResetStyle + sep + right[i]
	}
	return out
}

// paneLines draws the detail of the Item under the cursor of List l, as
// large as paneBox and cut at the bottom. For an Item with no detail, the
// pane is blank.
func (m *Model) paneLines(th theme, l *listState, dimmed bool) []string {
	it, ok := current(l)
	if !ok || it.Detail == "" {
		return nil
	}
	cw, ch := m.paneBox()
	pad := strings.Repeat(" ", m.margin())
	out := []string{""}
	for _, line := range m.docLines(l.docFor(it.Detail), cw, ch, th, dimmed) {
		if len(out) > ch {
			break
		}
		out = append(out, pad+line)
	}
	return out
}

// paneBox is the size in cells of the detail pane's content, inside its
// margins and below its blank first line, and at most maxDocWidth wide.
func (m *Model) paneBox() (int, int) {
	pw := m.width - m.paneSplit() - 1
	rows := max(0, m.height-listChrome)
	return max(1, min(pw-2*m.margin(), maxDocWidth)), max(0, rows-1)
}

// docLines draws d cols cells wide, with its images at most rows lines
// tall. An image Spout is still reading takes no lines yet, and one it cannot
// read is named instead. A dimmed document shows its text in one colour.
func (m *Model) docLines(d *document, cols, rows int, th theme, dimmed bool) []string {
	var out []string
	for _, p := range d.layout(cols, m.dark, m.graphemes) {
		if p.image == "" {
			l := p.text
			if dimmed {
				l = fg(th.subtle).Render(ansi.Strip(l))
			}
			out = append(out, l)
			continue
		}
		pad := strings.Repeat(" ", p.indent)
		pic := m.pictures[p.image]
		switch {
		case pic == nil:
		case pic.err != nil:
			out = append(out, pad+fg(th.muted).Render(ansi.Truncate(imageName(p)+": "+pic.err.Error(), cols-p.indent, "…")))
		default:
			for _, l := range m.pictureLines(pic, cols-p.indent, rows, th) {
				out = append(out, pad+l)
			}
		}
	}
	return out
}

// imageName is how an image that cannot be shown is named: by its alt text,
// or else its file name.
func imageName(p part) string {
	switch {
	case p.alt != "":
		return p.alt
	case strings.HasPrefix(p.image, "data:"):
		return "image"
	}
	return path.Base(p.image)
}

// pictureLines draws p in at most cols×rows cells: as placeholder cells
// once the terminal holds it placed at that size, and with half blocks
// otherwise.
func (m *Model) pictureLines(p *picture, cols, rows int, th theme) []string {
	size := p.cellsFor(cols, rows, m.cell)
	if m.drawsKitty() && p.id != 0 && p.placed == size {
		return placeholders(p.id, p.placed)
	}
	return p.draw(size, m.dark, th.color)
}

// listLines draws the warnings and the visible Items of List l, w cells
// wide, with or without their accessories. A List under an ActionPanel or
// Alert is dimmed and shows no selection.
func (m *Model) listLines(th theme, l *listState, dimmed bool, w int, accessories bool) []string {
	mx := m.margin()
	pad := strings.Repeat(" ", mx)
	var out []string
	for _, warning := range m.warnings() {
		out = append(out, pad+fg(th.warn).Render("▲ ")+fg(th.muted).Render(ansi.Truncate(m.clean(warning), w-2*mx-2, "…")))
	}
	empty := func(text string) []string {
		return append(out, "", lipgloss.PlaceHorizontal(w, lipgloss.Center, fg(th.muted).Render(text)))
	}
	switch {
	case len(l.items) == 0:
		return empty("No results")
	case len(l.matches) == 0:
		return empty("No matches")
	}
	look := m.rowLook(th, dimmed)
	end := min(len(l.matches), l.offset+m.listRows())
	for i := l.offset; i < end; i++ {
		mt := l.matches[i]
		out = append(out, m.row(l.items[mt.index], mt.highlight, i == l.cursor && !dimmed, look, w, accessories))
	}
	return out
}

// rowStyle is how one kind of row, selected or not, draws its parts.
type rowStyle struct {
	prefix, suffix                         string
	pad, title, match, subtitle, accessory lipgloss.Style
}

type rowLook struct{ normal, selected rowStyle }

func (m *Model) rowLook(th theme, dimmed bool) rowLook {
	mx := m.margin()
	plain := lipgloss.NewStyle()
	text, muted := plain, fg(th.muted)
	if dimmed {
		text, muted = fg(th.subtle), fg(th.subtle)
	}
	gutter := strings.Repeat(" ", mx)
	normal := rowStyle{
		prefix: gutter, suffix: gutter,
		pad: plain, title: text, match: fg(th.accent).Bold(true), subtitle: muted, accessory: muted,
	}
	if dimmed {
		normal.match = text
	}
	// The selection is inset one cell from the window's edges, like a
	// rounded highlight. Where a tint cannot be shown, a bar marks it.
	inset := strings.Repeat(" ", mx-1)
	var selected rowStyle
	if th.tint {
		bg := lipgloss.NewStyle().Background(th.selBg)
		selected = rowStyle{
			prefix: inset + bg.Render(" "), suffix: bg.Render(" ") + inset,
			pad: bg, title: bg.Bold(true), match: bg.Foreground(th.accent).Bold(true),
			subtitle: bg.Foreground(th.muted), accessory: bg.Foreground(th.muted),
		}
	} else {
		selected = rowStyle{
			prefix: inset + fg(th.accent).Render("▌"), suffix: " " + inset,
			pad: plain, title: plain.Bold(true), match: fg(th.accent).Bold(true).Underline(true),
			subtitle: muted, accessory: muted,
		}
	}
	return rowLook{normal: normal, selected: selected}
}

// row draws one Item, w cells wide: its title with matched characters
// highlighted, its subtitle, and its accessories against the right edge.
func (m *Model) row(it spout.Item, hl []int, selected bool, look rowLook, w int, accessories bool) string {
	s := look.normal
	if selected {
		s = look.selected
	}
	left := m.highlight(it.Title, hl, s.title, s.match)
	if it.Subtitle != "" {
		left += s.pad.Render("  ") + s.subtitle.Render(m.clean(it.Subtitle))
	}
	right := ""
	if it.Accessories != "" && accessories {
		right = s.accessory.Render(m.clean(it.Accessories))
	}
	inner := w - width(s.prefix) - width(s.suffix)
	return s.prefix + spread(left, right, inner, s.pad) + s.suffix
}

// detailWidth is the width Detail text wraps at.
func (m *Model) detailWidth() int {
	return max(1, min(m.width-2*m.margin(), maxDocWidth))
}

func (m *Model) detailRows() int { return max(1, m.height-detailChrome) }

// detailLines is Detail d laid out at the Detail width.
func (m *Model) detailLines(d *detailState) []string {
	return m.docLines(d.doc, m.detailWidth(), m.detailRows(), newTheme(m.dark, m.profile), false)
}

// detailView draws the visible text of Detail d, with a scroll thumb at the
// right edge when the text is longer than the screen.
func (m *Model) detailView(th theme, d *detailState) []string {
	pad := strings.Repeat(" ", m.margin())
	body := m.detailLines(d)
	rows := m.detailRows()
	end := min(len(body), d.scroll+rows)
	var out []string
	for _, l := range body[min(d.scroll, end):end] {
		out = append(out, pad+l)
	}
	if len(body) > rows && rows > 1 {
		thumb := d.scroll * (rows - 1) / (len(body) - rows)
		out = fillLines(out, rows)
		out[thumb] = fit(out[thumb], m.width-1, lipgloss.NewStyle()) + fg(th.accent).Render("▐")
	}
	return out
}

// alertDialog is the Alert: its question and the two keys, drawn on a raised
// block, or in a border where the terminal cannot tint a background.
func (m *Model) alertDialog(th theme, t *step, a *alert) string {
	ask := a.action.Title
	if t.command == "" {
		// A root Item's one action is only Open or Run, so the Alert asks
		// with the command's title, such as "Empty Trash".
		ask = a.item.Title
	}
	q := m.clean(question(ask))
	raised := lipgloss.NewStyle()
	if th.tint {
		raised = raised.Background(th.selBg)
	}
	confirm := lipgloss.NewStyle().Background(th.danger).Foreground(th.onDanger).Bold(true).Render(" ↵ Confirm ")
	if !th.color {
		confirm = lipgloss.NewStyle().Reverse(true).Bold(true).Render(" ↵ Confirm ")
	}
	cancel := raised.Foreground(th.muted).Render("  esc Cancel")
	inner := min(max(width(q)+2, 30), m.width-10)
	center := func(s string) string {
		s = ansi.Truncate(s, inner, "…")
		gap := inner - width(s)
		return raised.Render(strings.Repeat(" ", gap/2)) + s + raised.Render(strings.Repeat(" ", gap-gap/2))
	}
	body := []string{center(""), center(raised.Bold(true).Render(q)), center(""), center(confirm + cancel), center("")}
	if !th.tint {
		return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(th.danger).Padding(0, 2).
			Render(strings.Join(body, "\n"))
	}
	side := raised.Render("   ")
	for i, l := range body {
		body[i] = side + l + side
	}
	return strings.Join(body, "\n")
}

// narrowPanel is the width below which the ActionPanel is centred and may
// take the whole width, rather than sitting at the bottom right.
const narrowPanel = 60

// panelDialog draws ActionPanel p: the titles of its Item's actions, with
// the keys that run the first two straight from the List.
func (m *Model) panelDialog(th theme, p *actionPanel) string {
	actions := p.item.Actions
	keys := []string{"↵", "ctrl-↵"}
	inner := 24
	for i, a := range actions {
		w := width(m.clean(a.Title)) + 2
		if i < len(keys) {
			w += width(keys[i]) + 3
		}
		inner = max(inner, w)
	}
	limit := m.width/2 - 2
	if m.width < narrowPanel {
		limit = m.width - 2*m.margin() - 2
	}
	inner = max(1, min(inner, limit))

	end := min(len(actions), p.offset+maxPanelRows)
	var rows []string
	for i := p.offset; i < end; i++ {
		pad, title, key := lipgloss.NewStyle(), lipgloss.NewStyle(), fg(th.muted)
		lead := " "
		if i == p.cursor {
			if th.tint {
				pad = pad.Background(th.selBg)
				title, key = pad.Bold(true), pad.Foreground(th.muted)
				lead = pad.Render(" ")
			} else {
				title = title.Bold(true)
				lead = fg(th.accent).Render("▌")
			}
		}
		hint := ""
		if i < len(keys) {
			hint = key.Render(keys[i])
		}
		row := spread(title.Render(m.clean(actions[i].Title)), hint, inner-2, pad)
		rows = append(rows, lead+row+pad.Render(" "))
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(th.muted).
		Render(strings.Join(rows, "\n"))
}

// drawOver draws box over base with its top left corner at column x, row y.
func drawOver(base string, h int, box string, x, y int) string {
	lines := fillLines(strings.Split(base, "\n"), h)
	boxLines := strings.Split(box, "\n")
	x, y = max(0, x), max(0, y)
	for i, l := range boxLines {
		r := y + i
		if r >= len(lines) {
			break
		}
		left := ansi.Truncate(lines[r], x, "")
		left += strings.Repeat(" ", max(0, x-width(left)))
		lines[r] = left + ansi.ResetStyle + l + ansi.ResetStyle + ansi.TruncateLeft(lines[r], x+width(l), "")
	}
	return strings.Join(lines, "\n")
}

// bottomBar is the breadcrumb, or a Toast in its place, on the left and the
// key hints on the right. While a command runs, the spinner sits on the step
// being opened. When the bar is too narrow the hints go first, keeping the Esc
// hint longest, and then the breadcrumb loses its leading titles.
func (m *Model) bottomBar(th theme, t *step) string {
	mx := m.margin()
	n := m.width - 2*mx
	pad := strings.Repeat(" ", mx)

	var fitLeft func(int) string
	var minLeft int
	if m.toast != "" && (m.run == nil || !m.run.spinner) {
		toast := fg(th.ok).Render("✓ ") + m.clean(m.toast)
		fitLeft = func(room int) string { return ansi.Truncate(toast, room, "…") }
		minLeft = width(toast)
	} else {
		segs := m.crumbSegments(th, t)
		fitLeft = func(room int) string { return elideLeft(th, segs, room) }
		minLeft = width(segs[len(segs)-1]) + 4
	}
	minLeft = min(minLeft, n)

	pairs := m.hints(t)
	render := func(ps [][2]string) string {
		hs := make([]string, len(ps))
		for i, h := range ps {
			hs[i] = h[0] + " " + fg(th.muted).Render(h[1])
		}
		return strings.Join(hs, fg(th.subtle).Render("  ·  "))
	}
	keep := len(pairs)
	for keep > 0 && minLeft+3+width(render(pairs[len(pairs)-keep:])) > n {
		keep--
	}
	if keep == 0 {
		return pad + fit(fitLeft(n), n, lipgloss.NewStyle())
	}
	right := render(pairs[len(pairs)-keep:])
	left := fitLeft(n - width(right) - 3)
	return pad + left + strings.Repeat(" ", max(3, n-width(left)-width(right))) + right
}

// crumbSegments styles the breadcrumb's titles: the current one brightest,
// an error Detail's in the error colour, and the spinner on the step being
// opened while a command runs.
func (m *Model) crumbSegments(th theme, t *step) []string {
	cr := m.crumbs()
	segs := make([]string, len(cr))
	for i, c := range cr {
		segs[i] = fg(th.muted).Render(c)
	}
	last := len(segs) - 1
	segs[last] = cr[last]
	if t.detail != nil && t.detail.exitCode != 0 {
		segs[last] = fg(th.danger).Render("✕ " + cr[last])
	}
	if m.run == nil || !m.run.spinner {
		return segs
	}
	spin := fg(th.accent).Render(spinnerFrames[m.frame%len(spinnerFrames)]) + " "
	// A re-run after `return` loads the view already on screen rather than
	// a new step.
	if m.run.kind == pushRun {
		return append(segs, spin+fg(th.muted).Render(m.clean(m.run.picked.Title)))
	}
	segs[last] = spin + segs[last]
	return segs
}

// elideLeft joins breadcrumb segments, replacing leading ones with an ellipsis
// until they fit in room cells.
func elideLeft(th theme, segs []string, room int) string {
	sep := fg(th.subtle).Render(" › ")
	for i := range segs {
		parts := segs[i:]
		if i > 0 {
			parts = append([]string{fg(th.muted).Render("…")}, parts...)
		}
		if s := strings.Join(parts, sep); width(s) <= room {
			return s
		}
	}
	return ansi.Truncate(segs[len(segs)-1], room, "…")
}

// hints are the key hints of the bottom bar, as key and label pairs.
func (m *Model) hints(t *step) [][2]string {
	if m.run != nil {
		return [][2]string{{"esc", "stop"}}
	}
	back := [2]string{"esc", "back"}
	if len(m.stack) == 1 {
		back[1] = "quit"
	}
	if t.detail != nil {
		return [][2]string{{"↑↓", "scroll"}, {"↵", "close"}, back}
	}
	switch t.list.overlay.(type) {
	case *alert:
		return [][2]string{{"↵", "confirm"}, {"esc", "cancel"}}
	case *actionPanel:
		return [][2]string{{"↵", "run"}, {"esc", "close"}}
	}
	it, ok := current(t.list)
	if !ok || len(it.Actions) == 0 {
		return [][2]string{back}
	}
	return [][2]string{{"↵", m.clean(it.Actions[0].Title)}, {"ctrl-k", "actions"}, back}
}
