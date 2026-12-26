package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	markUser  = "◆"
	markItem  = "⏺"
	markReply = "➜"
	markTurn  = "✻"
)

const (
	margin      = ""
	bodyIndent  = "  "
	detailFirst = "  ⎿  "
	detailRest  = "     "
	gutterWidth = len(bodyIndent)
	detailWidth = len(detailRest)
)

func entry(mark, body string) string { return indent(body, margin+mark+" ", bodyIndent) }

func continued(body string) string { return indent(body, bodyIndent, bodyIndent) }

func detail(body string) string { return indent(body, detailFirst, detailRest) }

func paint(st lipgloss.Style, lines []string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = st.Render(l)
	}
	return strings.Join(out, "\n")
}

func wrapped(st lipgloss.Style, s string, w int) string {
	return continued(paint(st, wrapPlain(s, w-gutterWidth-1)))
}

func (m *model) note(s string, w int) string { return wrapped(m.th.faint, s, w) }

func (m *model) more(n int) string {
	return m.th.faint.Render(fmt.Sprintf("… +%d lines (ctrl+o to expand)", n))
}

func (m *model) gutter(first bool) string {
	if first {
		return m.th.soft.Background(m.th.boxBg).Render(margin + markUser + " ")
	}
	return m.th.box().Render(bodyIndent)
}

func (m *model) shaded(lines []string, w int) string {
	w = max(20, w)
	out := make([]string, len(lines))
	for i, l := range lines {
		line := m.gutter(i == 0) + l
		if pad := w - lipgloss.Width(line); pad > 0 {
			line += m.th.box().Render(strings.Repeat(" ", pad))
		}
		out[i] = line
	}
	return strings.Join(out, "\n")
}
