package tui

import (
	"image/color"

	"charm.land/bubbles/v2/textarea"
	"charm.land/lipgloss/v2"
)

type theme struct {
	dark    bool
	dim     lipgloss.Style
	faint   lipgloss.Style
	soft    lipgloss.Style
	value   lipgloss.Style
	bold    lipgloss.Style
	bad     lipgloss.Style
	ok      lipgloss.Style
	warn    lipgloss.Style
	fail    lipgloss.Style
	add     lipgloss.Style
	addSign lipgloss.Style
	del     lipgloss.Style
	delSign lipgloss.Style
	boxBg   color.Color
}

func newTheme(dark bool) theme {
	ld := lipgloss.LightDark(dark)
	t := theme{dark: dark}
	t.dim = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#6b6b6b"), lipgloss.Color("#999999")))
	t.faint = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#959595"), lipgloss.Color("#666666")))
	t.soft = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#7c7c7c"), lipgloss.Color("#808080")))
	t.value = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#555555"), lipgloss.Color("#b3b3b3")))
	t.bold = lipgloss.NewStyle().Bold(true)
	green := ld(lipgloss.Color("#3f8f4a"), lipgloss.Color("#7fb98a"))
	t.ok = lipgloss.NewStyle().Foreground(green)
	t.warn = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#a86d0a"), lipgloss.Color("#d9a75e")))
	t.fail = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#c0392b"), lipgloss.Color("#e07a6f")))
	t.bad = t.fail.Bold(true)
	t.add = lipgloss.NewStyle().Background(ld(lipgloss.Color("#ececec"), lipgloss.Color("#303030")))
	t.addSign = t.add.Foreground(green)
	t.del = t.faint
	t.delSign = t.fail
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
