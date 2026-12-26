package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type pickItem struct {
	label   string
	hint    string
	value   string
	current bool
}

type picker struct {
	title  string
	items  []pickItem
	sel    int
	onPick func(pickItem) tea.Cmd
}

func (p *picker) move(d int) { p.sel = (p.sel + d + len(p.items)) % len(p.items) }

func (p *picker) selectCurrent() {
	for i, it := range p.items {
		if it.current {
			p.sel = i
		}
	}
}

func (p *picker) view(th theme, width, height int) string {
	lines := []string{margin + th.bold.Render(p.title) + th.faint.Render("  ↑↓ enter · esc")}
	visible := max(3, min(len(p.items), height-8))
	start := max(0, p.sel-visible+1)
	col := 0
	for _, it := range p.items {
		col = max(col, ansi.StringWidth(it.label))
	}
	col = min(col, max(10, width-20))
	for i := start; i < len(p.items) && i < start+visible; i++ {
		it := p.items[i]
		mark := "  "
		if it.current {
			mark = "• "
		}
		label := clip(it.label, col)
		label += strings.Repeat(" ", max(0, col-ansi.StringWidth(label)))
		if i == p.sel {
			lines = append(lines, margin+th.soft.Render(markUser)+" "+mark+th.bold.Render(label)+"  "+th.dim.Render(it.hint))
		} else {
			lines = append(lines, bodyIndent+mark+th.dim.Render(label)+"  "+th.faint.Render(it.hint))
		}
	}
	return strings.Join(lines, "\n")
}

func (m *model) onPickerKey(k tea.KeyPressMsg) tea.Cmd {
	p := m.picker
	switch k.String() {
	case "up", "ctrl+p":
		p.move(-1)
	case "down", "ctrl+n":
		p.move(1)
	case "esc", "ctrl+c":
		m.picker = nil
	case "enter":
		m.picker = nil
		return p.onPick(p.items[p.sel])
	}
	return nil
}
