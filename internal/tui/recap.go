package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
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
		m.print(m.recapBlock(sanitize(msg.text, true)))
	}
}

type recapWord struct {
	text string
	code bool
	glue bool
}

func recapWords(text string) []recapWord {
	var out []recapWord
	parts := strings.Split(text, "`")
	for i, part := range parts {
		touches := i > 0 && part != "" && !startsSpace(part) && !endsSpace(parts[i-1])
		for j, w := range strings.Fields(part) {
			out = append(out, recapWord{text: w, code: i%2 == 1, glue: j == 0 && touches && len(out) > 0})
		}
	}
	return out
}

func startsSpace(s string) bool { return s != "" && strings.ContainsRune(" \t\n", rune(s[0])) }

func endsSpace(s string) bool { return s == "" || strings.ContainsRune(" \t\n", rune(s[len(s)-1])) }

func wrapWords(words []recapWord, w int) [][]recapWord {
	var lines [][]recapWord
	var cur []recapWord
	used := 0
	for _, wd := range words {
		ww := ansi.StringWidth(wd.text)
		gap := 1
		if wd.glue {
			gap = 0
		}
		if len(cur) > 0 && used+gap+ww > w && !wd.glue {
			lines, cur, used = append(lines, cur), nil, 0
		}
		if len(cur) > 0 {
			used += gap
		}
		cur, used = append(cur, wd), used+ww
	}
	if len(cur) > 0 {
		lines = append(lines, cur)
	}
	return lines
}

func (m *model) recapBlock(text string) block {
	words := recapWords("recap: " + text + " (ui.recap = 0 turns these off)")
	prose, code := m.th.faint.Italic(true), m.th.dim
	return func(w int) string {
		var lines []string
		for _, line := range wrapWords(words, max(10, w-gutterWidth-1)) {
			var sb strings.Builder
			for i, wd := range line {
				if i > 0 && !wd.glue {
					sb.WriteString(prose.Render(" "))
				}
				if wd.code {
					sb.WriteString(code.Render(wd.text))
				} else {
					sb.WriteString(prose.Render(wd.text))
				}
			}
			lines = append(lines, sb.String())
		}
		return entry(m.th.faint.Render(markRecap), strings.Join(lines, "\n"))
	}
}
