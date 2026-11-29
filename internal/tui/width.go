package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const variationSelector16 = '️'

// clean makes text safe to measure. Bubble Tea measures with grapheme
// clusters only when the terminal confirms Unicode core mode (2027), and with
// wcwidth otherwise. wcwidth counts a narrow symbol followed by VS16, such as
// ☀️, as one cell, yet tmux draws it as two, which garbles rows, and
// Terminal.app draws a two-cell glyph over a one-cell advance. Without mode
// 2027, clean drops VS16 after a narrow symbol. The symbol is then drawn in
// text presentation, one cell wide, everywhere.
func (m *Model) clean(s string) string { return clean(s, m.graphemes) }

func clean(s string, graphemes bool) string {
	if graphemes || !strings.ContainsRune(s, variationSelector16) {
		return s
	}
	var b strings.Builder
	var prev rune
	for _, r := range s {
		if dropVS16(r, prev) {
			continue
		}
		b.WriteRune(r)
		prev = r
	}
	return b.String()
}

func dropVS16(r, prev rune) bool {
	return r == variationSelector16 && ansi.StringWidthWc(string(prev)) == 1
}

// highlight renders title with the bytes at the offsets in hl drawn in hlStyle,
// dropping VS16 as clean does.
func (m *Model) highlight(title string, hl []int, base, hlStyle lipgloss.Style) string {
	var b, run strings.Builder
	inHL := false
	flush := func() {
		if run.Len() == 0 {
			return
		}
		if inHL {
			b.WriteString(hlStyle.Render(run.String()))
		} else {
			b.WriteString(base.Render(run.String()))
		}
		run.Reset()
	}
	next := 0
	var prev rune
	for i, r := range title {
		for next < len(hl) && hl[next] < i {
			next++
		}
		if !m.graphemes && dropVS16(r, prev) {
			continue
		}
		if h := next < len(hl) && hl[next] == i; h != inHL {
			flush()
			inHL = h
		}
		run.WriteRune(r)
		prev = r
	}
	flush()
	return b.String()
}

func width(s string) int { return lipgloss.Width(s) }

// fit truncates s to n cells and pads it with spaces drawn in pad.
func fit(s string, n int, pad lipgloss.Style) string {
	if width(s) > n {
		s = ansi.Truncate(s, n, "…")
	}
	if gap := n - width(s); gap > 0 {
		s += pad.Render(strings.Repeat(" ", gap))
	}
	return s
}

// spread lays out left and right on a line n cells wide, with right against
// the right edge. right is dropped when keeping it would leave left less than
// half the line.
func spread(left, right string, n int, pad lipgloss.Style) string {
	rw := width(right)
	if rw > 0 && width(left)+rw+2 > n && n-rw-2 < n/2 {
		rw = 0
	}
	if rw == 0 {
		return fit(left, n, pad)
	}
	left = ansi.Truncate(left, n-rw-2, "…")
	return left + pad.Render(strings.Repeat(" ", n-width(left)-rw)) + right
}
