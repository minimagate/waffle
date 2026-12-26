package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/michelangelogubinelli/waffle/internal/agent"
	"github.com/michelangelogubinelli/waffle/internal/guard"
)

func (m *model) View() tea.View {
	if !m.started {
		return tea.NewView("")
	}
	parts := m.footer()
	above := 0
	if groups := m.activity(); len(groups) > 0 {
		live := strings.Join(groups, "\n\n") + "\n"
		above = strings.Count(live, "\n") + 1
		parts = append([]string{live}, parts...)
	}
	v := tea.NewView(strings.Join(parts, "\n") + m.out.parity())
	v.Cursor = m.promptCursor(above)
	v.ReportFocus = true
	v.WindowTitle = "Waffle · " + m.eng.Repo().Name
	state := tea.ProgramStateIdle
	if m.busy() {
		state = tea.ProgramStateWorking
	} else if m.live.blocked {
		state = tea.ProgramStateBlocked
	}
	v.ProgramStatus = &tea.ProgramStatus{State: state, App: "waffle"}
	return v
}

func (m *model) activity() []string {
	var groups []string
	var calls []string
	for _, id := range m.live.order {
		calls = append(calls, m.callLine(m.live.tools[id].call, running, m.width, ""))
	}
	if len(calls) > 0 {
		groups = append(groups, strings.Join(calls, "\n"))
	}
	for _, id := range m.live.agentOrder {
		groups = append(groups, m.agentLine(m.live.agents[id]))
	}
	if m.live.working {
		groups = append(groups, m.workingLine()+m.thinking())
	}
	if p := m.pending(); p != "" {
		groups = append(groups, p)
	}
	return groups
}

func (m *model) thinking() string {
	s := m.live.reason.String()
	if m.opt.Thinking == 0 || strings.TrimSpace(s) == "" {
		return ""
	}
	if len(s) > 4096 {
		s = strings.ToValidUTF8(s[len(s)-4096:], "")
	}
	lines := thoughtLines(s, m.width-detailWidth-1)
	lines = lines[max(0, len(lines)-m.opt.Thinking):]
	return "\n" + detail(paint(m.th.faint.Italic(true), lines))
}

func (m *model) pending() string {
	steering, queued := m.eng.Queued()
	var lines []string
	add := func(text, when string) {
		tail := "  · " + when
		body := clip(oneLine(m.unsent(text)), m.width-len(margin)-2-lipgloss.Width(tail)-1)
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

func (m *model) unsent(text string) string {
	if raw, ok := m.sent[strings.TrimSpace(text)]; ok {
		return raw
	}
	return text
}

func (m *model) agentLine(a *liveAgent) string {
	info := " · " + elapsed(time.Since(a.start))
	if a.steps > 0 {
		info += " · " + plural(a.steps, "step")
	}
	meta := m.th.faint.Render(info)
	line := m.agentLead(m.spinner(a.start), m.width, m.shimmer(agent.DisplayName(a.name), a.start), a.title, meta)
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
		return margin + "press ctrl+c again to exit"
	}
	u := m.eng.Usage()
	mode := "auto"
	if m.eng.Mode() == guard.Plan {
		mode = m.th.warn.Render("plan")
	}
	pct := 0
	if u.ContextMax > 0 {
		pct = u.Context * 100 / u.ContextMax
	}
	items := []string{mode, m.tierName(), fmt.Sprintf("%d%% context", pct), money(u.Cost)}
	sep := m.th.faint.Render(" · ")
	for len(items) > 1 && lipgloss.Width(strings.Join(items, " · ")) > m.width-4 {
		items = items[:len(items)-1]
	}
	for i := 1; i < len(items); i++ {
		items[i] = m.th.dim.Render(items[i])
	}
	return margin + strings.Join(items, sep)
}
