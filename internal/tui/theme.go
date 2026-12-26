package tui

import (
	"image/color"

	"charm.land/bubbles/v2/textarea"
	"charm.land/lipgloss/v2"
)

type theme struct {
	dark   bool
	dim    lipgloss.Style
	faint  lipgloss.Style
	soft   lipgloss.Style
	value  lipgloss.Style
	bold   lipgloss.Style
	bad    lipgloss.Style
	ok     lipgloss.Style
	warn   lipgloss.Style
	fail   lipgloss.Style
	addBg  color.Color
	delBg  color.Color
	accent color.Color
	glyph  lipgloss.Style
	boxBg  color.Color
}

func newTheme(dark bool) theme {
	ld := lipgloss.LightDark(dark)
	t := theme{dark: dark}
	t.dim = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#6b6b6b"), lipgloss.Color("#999999")))
	t.faint = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#959595"), lipgloss.Color("#666666")))
	t.soft = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#7c7c7c"), lipgloss.Color("#808080")))
	t.value = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#555555"), lipgloss.Color("#b3b3b3")))
	t.bold = lipgloss.NewStyle().Bold(true)
	green := ld(lipgloss.Color("#2c7a39"), lipgloss.Color("#4eba65"))
	t.ok = lipgloss.NewStyle().Foreground(green)
	t.warn = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#966c1e"), lipgloss.Color("#ffc107")))
	t.fail = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#ab2b3f"), lipgloss.Color("#ff6b80")))
	t.bad = t.fail.Bold(true)
	t.addBg = ld(lipgloss.Color("#dcf5e0"), lipgloss.Color("#10301a"))
	t.delBg = ld(lipgloss.Color("#fbe1e3"), lipgloss.Color("#3d1015"))
	t.accent = ld(lipgloss.Color("#5A64C8"), lipgloss.Color("#B1B9F9"))
	t.glyph = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#B5651A"), lipgloss.Color("#EBA640")))
	t.boxBg = ld(lipgloss.Color("#f0f0f0"), lipgloss.Color("#2b2b2b"))
	return t
}

func (t theme) box() lipgloss.Style { return lipgloss.NewStyle().Background(t.boxBg) }

func (t theme) inputStyles() textarea.Styles {
	st := textarea.DefaultStyles(t.dark)
	bg := t.box()
	for _, s := range []*textarea.StyleState{&st.Focused, &st.Blurred} {
		s.Base = bg
		s.Text = bg
		s.CursorLine = bg
		s.EndOfBuffer = bg
		s.Placeholder = s.Placeholder.Background(t.boxBg)
		s.Prompt = bg
	}
	return st
}
