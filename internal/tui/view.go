package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	lenPrompt       = 2 // the width of the search bar's "> " prompt
	maxWarningLines = 5
)

var (
	dimStyle       = lipgloss.NewStyle().Faint(true)
	boldStyle      = lipgloss.NewStyle().Bold(true)
	pointerStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("5")).Bold(true)
	highlightStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true)
	toastStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	warningStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Faint(true)
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (m *Model) View() tea.View {
	t := m.top()
	lines := []string{dimStyle.Render(ansi.Truncate(m.breadcrumb(), m.width, "…"))}
	var cursor *tea.Cursor
	switch t.kind {
	case listView:
		lines = append(lines, m.input.View())
		if m.run == nil {
			cursor = m.input.Cursor()
			if cursor != nil {
				cursor.Y = 1
			}
		}
		lines = append(lines, m.warningLines()...)
		lines = append(lines, m.listLines(t)...)
	case detailView:
		lines = append(lines, "")
		body := m.detailLines(t)
		end := min(len(body), t.scroll+m.detailRows())
		lines = append(lines, body[min(t.scroll, end):end]...)
	case alertView:
		lines = append(lines, "", boldStyle.Render(ansi.Truncate(question(t.title), m.width, "…")))
	}
	for len(lines) < m.height-1 {
		lines = append(lines, "")
	}
	lines = append(lines[:max(0, m.height-1)], m.footer(t))
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	v.Cursor = cursor
	return v
}

func (m *Model) breadcrumb() string {
	titles := make([]string, len(m.stack))
	for i, s := range m.stack {
		titles[i] = s.title
	}
	return strings.Join(titles, " › ")
}

// question turns an Alert's title, such as "Force quit sleep", into a question.
func question(title string) string {
	if strings.HasSuffix(title, "?") || strings.HasSuffix(title, ".") || strings.HasSuffix(title, "!") {
		return title
	}
	return title + "?"
}

// warningLines are the startup warnings, shown on the root List only.
func (m *Model) warningLines() []string {
	if len(m.stack) != 1 || len(m.warnings) == 0 {
		return nil
	}
	shown := m.warnings
	var out []string
	if len(shown) > maxWarningLines {
		shown = shown[:maxWarningLines-1]
	}
	for _, w := range shown {
		out = append(out, warningStyle.Render(ansi.Truncate("! "+w, m.width, "…")))
	}
	if len(m.warnings) > len(shown) {
		out = append(out, warningStyle.Render(fmt.Sprintf("! and %d more warnings", len(m.warnings)-len(shown))))
	}
	return out
}

// listRows is how many Items fit on screen.
func (m *Model) listRows() int {
	return max(1, m.height-3-len(m.warningLines()))
}

func (m *Model) detailRows() int { return max(1, m.height-3) }

func (m *Model) listLines(t *step) []string {
	switch {
	case len(t.items) == 0:
		return []string{"", dimStyle.Render("  No results")}
	case len(t.matches) == 0:
		return []string{"", dimStyle.Render("  No matches")}
	}
	end := min(len(t.matches), t.offset+m.listRows())
	var out []string
	for i := t.offset; i < end; i++ {
		mt := t.matches[i]
		out = append(out, m.row(t, mt, i == t.cursor))
	}
	return out
}

// row draws one Item: pointer, title with highlights, dim subtitle, and dim
// accessories against the right edge.
func (m *Model) row(t *step, mt match, selected bool) string {
	it := t.items[mt.index]
	pointer := "  "
	if selected {
		pointer = pointerStyle.Render("›") + " "
	}
	left := pointer + highlightTitle(it.Title, mt.highlight, selected)
	if it.Subtitle != "" {
		left += "  " + dimStyle.Render(it.Subtitle)
	}
	right := ""
	if it.Accessories != "" {
		right = dimStyle.Render(it.Accessories)
	}
	rw := lipgloss.Width(right)
	if rw > 0 && rw+lipgloss.Width(pointer)+4 > m.width {
		right, rw = "", 0
	}
	room := m.width - rw
	if rw > 0 {
		room -= 2
	}
	left = ansi.Truncate(left, room, "…")
	if rw == 0 {
		return left
	}
	return left + strings.Repeat(" ", max(2, m.width-lipgloss.Width(left)-rw)) + right
}

func highlightTitle(title string, highlight []int, selected bool) string {
	base := lipgloss.NewStyle()
	if selected {
		base = boldStyle
	}
	if len(highlight) == 0 {
		return base.Render(title)
	}
	var b strings.Builder
	next := 0
	for i, r := range title {
		if next < len(highlight) && highlight[next] == i {
			b.WriteString(highlightStyle.Render(string(r)))
			next++
			continue
		}
		b.WriteString(base.Render(string(r)))
	}
	return b.String()
}

// detailLines is t's text wrapped to the screen width.
func (m *Model) detailLines(t *step) []string {
	text := strings.NewReplacer("\r\n", "\n", "\r", "", "\t", "    ").Replace(t.text)
	return strings.Split(ansi.Wrap(text, max(1, m.width), ""), "\n")
}

func (m *Model) footer(t *step) string {
	left := ""
	switch {
	case m.run != nil && m.run.spinner:
		left = dimStyle.Render(spinnerFrames[m.frame%len(spinnerFrames)] + " Running " + m.run.name + "…")
	case m.toast != "":
		left = toastStyle.Render("✓ " + m.toast)
	}
	right := dimStyle.Render(m.hints(t))
	rw := lipgloss.Width(right)
	left = ansi.Truncate(left, max(0, m.width-rw-2), "…")
	return left + strings.Repeat(" ", max(1, m.width-lipgloss.Width(left)-rw)) + right
}

func (m *Model) hints(t *step) string {
	back := "esc back"
	if len(m.stack) == 1 {
		back = "esc quit"
	}
	if m.run != nil {
		return "esc stop"
	}
	switch t.kind {
	case detailView:
		return "↑↓ scroll · ↵ close · " + back
	case alertView:
		return "↵ confirm · esc cancel"
	}
	if len(t.matches) == 0 {
		return back
	}
	return "↵ open · " + back
}
