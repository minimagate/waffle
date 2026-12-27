package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/minimagate/waffle/internal/agent"
	"github.com/minimagate/waffle/internal/guard"
)

func (m *model) View() tea.View {
	if !m.started {
		return tea.NewView("")
	}
	parts := m.footer()
	above := 0
	groups := m.activity()
	if m.intro {
		groups = append([]string{m.liveHeader()}, groups...)
	}
	if len(groups) > 0 {
		live := strings.Join(groups, "\n\n") + "\n"
		above = strings.Count(live, "\n") + 1
		parts = append([]string{live}, parts...)
	}
	v := tea.NewView(strings.Join(parts, "\n") + m.out.parity())
	v.Cursor = m.promptCursor(above)
	v.ReportFocus = true
	v.WindowTitle = m.windowTitle()
	v.ProgramStatus = m.programStatus()
	v.ProgramResume = m.programResume()
	return v
}

func (m *model) activity() []string {
	var groups []string
	if t := m.streaming(); t != "" {
		groups = append(groups, t)
	}
	var calls []string
	for _, id := range m.live.order {
		if c := m.live.tools[id]; c != nil {
			calls = append(calls, m.callLine(c, running, m.width, ""))
		}
	}
	if len(calls) > 0 {
		groups = append(groups, strings.Join(calls, "\n"))
	}
	if m.live.working || m.live.compacting {
		groups = append(groups, m.workingLine())
	}
	for _, id := range m.live.agentOrder {
		if a := m.live.agents[id]; a != nil {
			groups = append(groups, m.agentLine(a))
		}
	}
	if p := m.pending(); p != "" {
		groups = append(groups, p)
	}
	return groups
}

type liveView struct {
	raw   string
	width int
	first bool
	dark  bool
	text  string
}

func (m *model) streaming() string {
	t := strings.TrimSpace(m.live.stream.String())
	if t == "" {
		return ""
	}
	first := !m.live.replying
	if v := m.live.view; v.raw != t || v.width != m.width || v.first != first || v.dark != m.th.dark {
		m.live.view = liveView{raw: t, width: m.width, first: first, dark: m.th.dark, text: m.replyBlock(t, first)(m.width)}
	}
	lines := strings.Split(m.live.view.text, "\n")
	if room := max(4, m.height-12); len(lines) > room {
		lines = lines[len(lines)-room:]
	}
	return strings.Join(lines, "\n")
}

func (m *model) pending() string {
	steering, queued := m.eng.Queued()
	var lines []string
	add := func(text, when string) {
		tail := "  · " + when
		body := clip(oneLine(m.unsent(text)), m.width-len(margin)-1-lipgloss.Width(tail)-1)
		lines = append(lines, margin+m.th.faint.Render(markUser)+" "+m.th.dim.Render(body)+m.th.faint.Render(tail))
	}
	for _, q := range steering {
		add(q, "at the next step")
	}
	for _, q := range queued {
		add(q, "after this turn")
	}
	return strings.Join(lines, "\n")
}

func (m *model) unsent(text string) string { return m.peekSent(text) }

func (m *model) agentLine(a *liveAgent) string {
	info := " · " + elapsed(time.Since(a.start))
	if a.steps > 0 {
		info += " · " + plural(a.steps, "step")
	}
	meta := m.th.faint.Render(info)
	hue := m.hue(a.hue)
	line := m.agentLead(spin(a.start, lipgloss.NewStyle().Foreground(hue)), m.width, shimmerBetween(agent.DisplayName(a.name), a.start, hue, m.th.glint), a.title, meta)
	if a.last != nil {
		line += "\n" + m.th.faint.Render(detailFirst+clip(m.callText(a.last), m.width-detailWidth-1))
	}
	return line
}

const keptBlankLine = "\u00a0"

func (m *model) footer() []string {
	switch {
	case m.picker != nil:
		return []string{m.picker.view(m.th, m.width, m.height), keptBlankLine}
	case m.menu != nil:
		return []string{m.promptBox(), m.menu.view(m.th, m.width), keptBlankLine}
	}
	return []string{m.promptBox(), "", m.statusLine(), keptBlankLine}
}

func (m *model) statusLine() string {
	if time.Since(m.quitAt) < 2*time.Second {
		return m.th.dim.Render("Press ctrl+c again to exit")
	}
	u := m.eng.Usage()
	pct := 0
	if u.ContextMax > 0 {
		pct = u.Context * 100 / u.ContextMax
		if u.Context > 0 {
			pct = max(1, pct)
		}
	}
	items := []string{m.tierName(), fmt.Sprintf("%d%% context", pct), money(u.Cost)}
	if m.eng.Mode() == guard.Plan {
		items = append([]string{"Plan"}, items...)
	}
	for len(items) > 1 && lipgloss.Width(strings.Join(items, " · ")) > m.width-2 {
		items = items[:len(items)-1]
	}
	for i := range items {
		if items[i] == "Plan" && i == 0 {
			items[i] = m.th.warn.Render(items[i])
		} else {
			items[i] = m.th.dim.Render(items[i])
		}
	}
	return strings.Join(items, m.th.faint.Render(" · "))
}
