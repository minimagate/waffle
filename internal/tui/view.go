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
	body := strings.Join(parts, "\n")
	top := ""
	if m.intro {
		top = m.liveHeader() + "\n\n"
	}
	if pad := m.height - m.out.rows - strings.Count(top+body, "\n") - 1; pad > 0 && !m.out.blank {
		top += strings.Repeat("\n", pad)
	}
	body = top + body
	above += strings.Count(top, "\n")
	v := tea.NewView(body + m.out.parity())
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
	if t := m.streaming(); t != "" {
		groups = append(groups, t)
	}
	var calls []string
	for _, id := range m.live.order {
		calls = append(calls, m.callLine(m.live.tools[id].call, running, m.width, ""))
	}
	if len(calls) > 0 {
		groups = append(groups, strings.Join(calls, "\n"))
	}
	if m.live.working || m.live.compacting {
		groups = append(groups, m.workingLine())
	}
	for _, id := range m.live.agentOrder {
		groups = append(groups, m.agentLine(m.live.agents[id]))
	}
	if p := m.pending(); p != "" {
		groups = append(groups, p)
	}
	return groups
}

type liveView struct {
	size, width int
	first       bool
	text        string
}

func (m *model) streaming() string {
	t := strings.TrimSpace(m.live.stream.String())
	if t == "" {
		return ""
	}
	first := !m.live.replying
	if v := m.live.view; v.size != len(t) || v.width != m.width || v.first != first {
		m.live.view = liveView{size: len(t), width: m.width, first: first, text: m.replyBlock(t, first)(m.width)}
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
		return bodyIndent + "press ctrl+c again to exit"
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
		items = append([]string{"plan"}, items...)
	}
	for len(items) > 1 && lipgloss.Width(strings.Join(items, " · ")) > m.width-4 {
		items = items[:len(items)-1]
	}
	for i := range items {
		if items[i] == "plan" && i == 0 {
			items[i] = m.th.warn.Render(items[i])
		} else {
			items[i] = m.th.dim.Render(items[i])
		}
	}
	return bodyIndent + strings.Join(items, m.th.faint.Render(" · "))
}
