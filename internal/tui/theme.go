package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

// theme holds every colour the views use, picked for the terminal's
// background and colour depth.
type theme struct {
	muted, subtle, accent, selBg, ok, warn, danger, onDanger color.Color
	// tint says whether a tinted background survives the terminal's colour
	// depth; without it the selection is drawn with a bar instead.
	tint bool
	// color is false when the terminal shows no colour at all.
	color bool
}

func newTheme(dark bool, profile colorprofile.Profile) theme {
	c := lipgloss.Color
	if profile <= colorprofile.ANSI {
		// Downsampling hex colours to 16 picks the nearest of xterm's default
		// palette, which turns these greys cyan. Naming the ANSI slots lets the
		// user's terminal theme decide how they look.
		return theme{
			muted: c("8"), subtle: c("8"), accent: c("5"), selBg: lipgloss.NoColor{},
			ok: c("2"), warn: c("3"), danger: c("1"), onDanger: c("15"),
			color: profile == colorprofile.ANSI,
		}
	}
	ld := lipgloss.LightDark(dark)
	return theme{
		muted:    ld(c("#6B7080"), c("#8C91A1")),
		subtle:   ld(c("#CDD1DA"), c("#3A3F4C")),
		accent:   ld(c("#6D28D9"), c("#A78BFA")),
		selBg:    ld(c("#EEE9FD"), c("#2A2640")),
		ok:       ld(c("#15803D"), c("#4ADE80")),
		warn:     ld(c("#B45309"), c("#FBBF24")),
		danger:   ld(c("#B91C1C"), c("#F87171")),
		onDanger: c("#FFFFFF"),
		tint:     true,
		color:    true,
	}
}

func fg(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
