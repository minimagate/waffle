package tui

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

type diffRow struct {
	kind byte
	num  string
	text string
}

type span struct {
	text string
	fg   color.Color
	bold bool
}

func parseDiff(diff string) []diffRow {
	var rows []diffRow
	for _, l := range strings.Split(diff, "\n") {
		if l == "" {
			continue
		}
		num, text, _ := strings.Cut(l[1:], "\t")
		rows = append(rows, diffRow{kind: l[0], num: num, text: strings.ReplaceAll(text, "\t", "    ")})
	}
	var out []diffRow
	for i := 0; i < len(rows); {
		j := i
		for j < len(rows) && rows[j].kind == ' ' {
			j++
		}
		if j-i > 5 && i > 0 && j < len(rows) {
			out = append(out, rows[i:i+2]...)
			out = append(out, diffRow{kind: '.'})
			out = append(out, rows[j-2:j]...)
			i = j
			continue
		}
		if j == i {
			out = append(out, rows[i])
			i++
			continue
		}
		out = append(out, rows[i:j]...)
		i = j
	}
	return out
}

func (m *model) highlight(path string, lines []string) [][]span {
	out := make([][]span, len(lines))
	plain := func() [][]span {
		for i, l := range lines {
			out[i] = []span{{text: l}}
		}
		return out
	}
	lexer := lexers.Match(path)
	if lexer == nil {
		return plain()
	}
	name := "monokai"
	if !m.th.dark {
		name = "monokailight"
	}
	style := styles.Get(name)
	it, err := chroma.Coalesce(lexer).Tokenise(nil, strings.Join(lines, "\n")+"\n")
	if err != nil {
		return plain()
	}
	row := 0
	for _, tok := range it.Tokens() {
		e := style.Get(tok.Type)
		for i, part := range strings.Split(tok.Value, "\n") {
			if i > 0 {
				row++
			}
			if part == "" || row >= len(out) {
				continue
			}
			sp := span{text: part, bold: e.Bold == chroma.Yes}
			if e.Colour.IsSet() {
				sp.fg = lipgloss.Color(e.Colour.String())
			}
			out[row] = append(out[row], sp)
		}
	}
	return out
}

func (m *model) highlightRows(path string, rows []diffRow) [][]span {
	out := make([][]span, len(rows))
	side := func(keep byte) {
		var idx []int
		var lines []string
		flush := func() {
			for k, spans := range m.highlight(path, lines) {
				if rows[idx[k]].kind == keep || out[idx[k]] == nil {
					out[idx[k]] = spans
				}
			}
			idx, lines = nil, nil
		}
		for i, r := range rows {
			switch r.kind {
			case '.':
				flush()
			case ' ', keep:
				idx, lines = append(idx, i), append(lines, r.text)
			}
		}
		flush()
	}
	side('+')
	side('-')
	return out
}

func wrapSpans(spans []span, w int) [][]span {
	w = max(4, w)
	lines := [][]span{nil}
	used := 0
	for _, sp := range spans {
		rest := sp.text
		for rest != "" {
			if used == w {
				lines = append(lines, nil)
				used = 0
			}
			cut, width := 0, 0
			for g := uniseg.NewGraphemes(rest); g.Next(); {
				gw := g.Width()
				if used+width+gw > w {
					break
				}
				width += gw
				_, cut = g.Positions()
			}
			if cut == 0 {
				lines = append(lines, nil)
				used = 0
				continue
			}
			part := sp
			part.text = rest[:cut]
			lines[len(lines)-1] = append(lines[len(lines)-1], part)
			used += width
			rest = rest[cut:]
		}
	}
	return lines
}

func (m *model) diff(diff, path string, w, limit int) string {
	rows := parseDiff(diff)
	more := 0
	if limit > 0 && len(rows) > limit {
		rows, more = rows[:limit], len(rows)-limit
	}
	digits := 1
	for _, r := range rows {
		if n, err := strconv.Atoi(r.num); err == nil {
			digits = max(digits, len(strconv.Itoa(n)))
		}
	}
	w = max(20, w)
	textW := w - digits - 3
	var out []string
	spans := m.highlightRows(path, rows)
	for ri, r := range rows {
		if r.kind == '.' {
			out = append(out, m.th.faint.Render(strings.Repeat(" ", digits-1)+"⋯"))
			continue
		}
		var bg color.Color
		num, sign := m.th.faint, lipgloss.NewStyle()
		switch r.kind {
		case '+':
			bg, num, sign = m.th.addBg, m.th.ok, m.th.ok
		case '-':
			bg, num, sign = m.th.delBg, m.th.fail, m.th.fail
		}
		paint := func(st lipgloss.Style) lipgloss.Style {
			if bg != nil {
				return st.Background(bg)
			}
			return st
		}
		mark := " "
		if r.kind != ' ' {
			mark = string(r.kind)
		}
		for i, line := range wrapSpans(spans[ri], textW) {
			var sb strings.Builder
			if i == 0 {
				sb.WriteString(paint(num).Render(fmt.Sprintf("%*s ", digits, r.num)))
			} else {
				sb.WriteString(paint(lipgloss.NewStyle()).Render(strings.Repeat(" ", digits+1)))
			}
			sb.WriteString(paint(sign).Render(mark + " "))
			used := 0
			for _, sp := range line {
				st := paint(lipgloss.NewStyle().Bold(sp.bold))
				if sp.fg != nil {
					st = st.Foreground(sp.fg)
				}
				sb.WriteString(st.Render(sp.text))
				used += ansi.StringWidth(sp.text)
			}
			if pad := textW - used; pad > 0 {
				sb.WriteString(paint(lipgloss.NewStyle()).Render(strings.Repeat(" ", pad)))
			}
			out = append(out, sb.String())
		}
	}
	if more > 0 {
		out = append(out, m.more(more))
	}
	return strings.Join(out, "\n")
}
