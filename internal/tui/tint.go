package tui

import (
	"regexp"
	"sort"
	"strings"
)

var fileToken = regexp.MustCompile(`(?:^|\s)(&\S+)`)

func (m *model) leadToken(text string) string {
	t := strings.TrimLeft(text, " ")
	if cmd := m.commandWord(t); cmd != "" {
		return cmd
	}
	if strings.HasPrefix(t, "!") {
		return "!"
	}
	word, _, _ := strings.Cut(firstLine(t), " ")
	if name, ok := strings.CutPrefix(strings.TrimRight(word, ",:;."), "@"); ok {
		for _, a := range m.eng.Agents() {
			if strings.EqualFold(a.Name, name) {
				return "@" + name
			}
		}
	}
	return ""
}

func (m *model) tint(plain []string, text string) []string {
	box, accent := m.th.box(), m.th.box().Foreground(m.th.accent)
	lead := m.leadToken(text)
	out := make([]string, len(plain))
	for i, line := range plain {
		var marks [][2]int
		if k := strings.Index(line, lead); i == 0 && lead != "" && k >= 0 && strings.TrimSpace(line[:k]) == "" {
			marks = append(marks, [2]int{k, k + len(lead)})
		}
		for _, f := range fileToken.FindAllStringSubmatchIndex(line, -1) {
			marks = append(marks, [2]int{f[2], f[3]})
		}
		sort.Slice(marks, func(a, b int) bool { return marks[a][0] < marks[b][0] })
		var sb strings.Builder
		at := 0
		for _, mk := range marks {
			if mk[0] < at {
				continue
			}
			sb.WriteString(box.Render(line[at:mk[0]]))
			sb.WriteString(accent.Render(line[mk[0]:mk[1]]))
			at = mk[1]
		}
		sb.WriteString(box.Render(line[at:]))
		out[i] = sb.String()
	}
	return out
}
