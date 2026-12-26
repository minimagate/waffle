package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

const markRecap = "※"

type recapMsg struct {
	text string
	idle time.Time
}

type recapState struct {
	idle  time.Time
	asked bool
}

func (m *model) maybeRecap() tea.Cmd {
	r := &m.recap
	if m.opt.Recap <= 0 || m.busy() || r.idle.IsZero() || r.asked || time.Since(r.idle) < m.opt.Recap {
		return nil
	}
	r.asked = true
	eng, idle := m.eng, r.idle
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		text, _ := eng.Recap(ctx)
		return recapMsg{text: text, idle: idle}
	}
}

func (m *model) onRecap(msg recapMsg) {
	if msg.text != "" && msg.idle.Equal(m.recap.idle) && !m.busy() {
		m.print(m.recapBlock(msg.text))
	}
}

func (m *model) recapBlock(text string) block {
	full := "recap: " + strings.Join(strings.Fields(text), " ") + " (ui.recap = 0 turns these off)"
	return func(w int) string {
		body := paint(m.th.faint.Italic(true), wrapPlain(full, w-gutterWidth-1))
		return entry(m.th.faint.Render(markRecap), body)
	}
}
