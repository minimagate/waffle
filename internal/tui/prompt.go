package tui

import (
	"regexp"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/guard"
)

func newInput() textarea.Model {
	ta := textarea.New()
	ta.Prompt = ""
	ta.ShowLineNumbers = false
	ta.SetHeight(1)
	ta.DynamicHeight = true
	ta.MaxHeight = 10
	ta.CharLimit = 0
	km := textarea.DefaultKeyMap()
	km.InsertNewline = key.NewBinding(key.WithKeys("shift+enter", "ctrl+j"))
	km.TransposeCharacterBackward = key.NewBinding(key.WithKeys())
	ta.KeyMap = km
	ta.SetVirtualCursor(false)
	ta.Focus()
	return ta
}

func (m *model) promptBox() string {
	if !m.search.on {
		lines := strings.Split(m.input.View(), "\n")
		if v := m.input.Value(); v != "" {
			lines = m.tint(strings.Split(ansi.Strip(m.input.View()), "\n"), v)
		}
		return m.shaded(lines, m.width)
	}
	hit := sanitize(m.history.find(m.search.query, m.search.skip), true)
	hit = strings.ReplaceAll(hit, "\n", " ")
	line := "Search " + m.search.query + "  " + clip(hit, m.width-ansi.StringWidth(m.search.query)-16)
	return m.shaded([]string{m.th.box().Render(line)}, m.width)
}

func (m *model) promptCursor(above int) *tea.Cursor {
	if m.picker != nil || m.search.on {
		return nil
	}
	c := m.input.Cursor()
	if c == nil {
		return nil
	}
	return &tea.Cursor{Position: tea.Position{X: c.X + gutterWidth, Y: c.Y + above}, Shape: -1}
}

func (m *model) onKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	switch k.String() {
	case "enter":
		return m.submit(false), true
	case "alt+enter":
		return m.submit(true), true
	case "esc":
		switch {
		case m.live.working:
			m.restore(m.eng.Cancel())
		case m.compactCancel != nil:
			m.compactCancel()
		}
		return nil, true
	case "shift+tab":
		if m.eng.Mode() == guard.Auto {
			m.eng.SetMode(guard.Plan)
		} else {
			m.eng.SetMode(guard.Auto)
		}
		return nil, true
	case "up":
		return nil, m.historyMove(-1)
	case "down":
		return nil, m.historyMove(1)
	case "ctrl+r":
		m.search = search{on: true}
		return nil, true
	case "ctrl+o":
		if m.lastFull != nil {
			m.print(m.lastFull)
		}
		return nil, true
	case "ctrl+y", "ctrl+t":
		if err := m.eng.Override(k.String() == "ctrl+t"); err != nil {
			m.print(m.noteBlock(err.Error()))
		} else {
			m.live.blocked = false
		}
		return nil, true
	case "ctrl+c":
		switch {
		case m.input.Value() != "":
			m.input.Reset()
		case m.live.working:
			m.restore(m.eng.Cancel())
		case m.compactCancel != nil:
			m.compactCancel()
		case time.Since(m.quitAt) < 2*time.Second:
			return tea.Quit, true
		default:
			m.quitAt = time.Now()
		}
		return nil, true
	case "ctrl+d":
		if m.input.Value() == "" {
			return tea.Quit, true
		}
	}
	return nil, false
}

func (m *model) historyMove(delta int) bool {
	if len(m.history.items) == 0 {
		return false
	}
	if delta < 0 && m.input.Line() > 0 {
		return false
	}
	if delta > 0 && m.input.Line() < m.input.LineCount()-1 {
		return false
	}
	if s, ok := m.history.step(delta, m.input.Value()); ok {
		m.input.SetValue(s)
		m.input.MoveToEnd()
	}
	return true
}

func (m *model) onSearchKey(k tea.KeyPressMsg) {
	s := &m.search
	switch k.String() {
	case "esc", "ctrl+c":
		s.on = false
	case "enter", "tab":
		if hit := m.history.find(s.query, s.skip); hit != "" {
			m.input.SetValue(hit)
			m.input.MoveToEnd()
		}
		s.on = false
	case "ctrl+r":
		if m.history.find(s.query, s.skip+1) != "" {
			s.skip++
		}
	case "backspace":
		if r := []rune(s.query); len(r) > 0 {
			s.query, s.skip = string(r[:len(r)-1]), 0
		}
	default:
		if t := k.Key().Text; t != "" {
			s.query, s.skip = s.query+t, 0
		}
	}
}

var commandLike = regexp.MustCompile(`^/[a-z][a-z0-9-]*$`)

func (m *model) submit(followUp bool) tea.Cmd {
	raw := strings.TrimSpace(m.input.Value())
	if raw == "" {
		return nil
	}
	m.input.Reset()
	m.menu = nil
	text := m.pastes.expand(raw)
	if len(text) <= historyEntry {
		m.history.add(text)
	} else {
		m.history.add(raw)
	}
	exp, custom := m.eng.Expand(text)
	in := client.Parse(text, m.eng.Session().Meta.Cwd)
	if custom {
		in = client.Expanded(text, exp, m.eng.Session().Meta.Cwd)
		text = exp
	}
	if in.Kind == client.Message && !custom && commandLike.MatchString(text) {
		m.print(m.noteBlock(text + " is not a command · /help lists them"))
		return nil
	}
	switch in.Kind {
	case client.Command:
		return m.command(in)
	case client.Bang:
		return m.bang(in.Text)
	}
	if m.live.compacting {
		m.print(m.noteBlock("Compacting; press esc first"))
		m.input.SetValue(raw)
		m.input.MoveToEnd()
		return nil
	}
	m.recordSent(text, raw)
	if followUp {
		m.eng.FollowUp(in)
	} else {
		m.eng.Submit(in)
	}
	return nil
}

func (m *model) restore(queued []string) {
	if len(queued) == 0 {
		return
	}
	for i, q := range queued {
		if raw, ok := m.popSent(q); ok {
			queued[i] = raw
		}
	}
	m.returned += len(queued)
	text := strings.Join(queued, "\n\n")
	if cur := strings.TrimSpace(m.input.Value()); cur != "" {
		text += "\n\n" + cur
	}
	m.input.SetValue(text)
	m.input.MoveToEnd()
}
