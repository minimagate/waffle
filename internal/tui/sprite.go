package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

var waffleSprite = []string{
	".khhhhhhk.",
	"kpqopqopqr",
	"oqloqloqlo",
	"oooooooooo",
	"opqopqopqo",
	"rqloqloqlr",
	"srrrrrrrrs",
	".ssssssss.",
}

var waffleInk = map[byte]string{
	'h': "#f8d488", 'k': "#f2bc5c", 'o': "#eba640", 'r': "#d38a2c",
	's': "#9a5414", 'p': "#8e4a12", 'q': "#b5651a", 'l': "#d88a2e",
}

func spriteLines(rows []string, ink map[byte]string) []string {
	var lines []string
	for y := 0; y+1 < len(rows); y += 2 {
		var b strings.Builder
		for x := range len(rows[y]) {
			top, topOk := ink[rows[y][x]]
			bot, botOk := ink[rows[y+1][x]]
			switch {
			case topOk && botOk:
				b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(top)).Background(lipgloss.Color(bot)).Render("▀"))
			case topOk:
				b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(top)).Render("▀"))
			case botOk:
				b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(bot)).Render("▄"))
			default:
				b.WriteByte(' ')
			}
		}
		lines = append(lines, b.String())
	}
	return lines
}

var waffleArt = spriteLines(waffleSprite, waffleInk)

func beside(art, text []string, gap string) []string {
	n := max(len(art), len(text))
	out := make([]string, n)
	for i := range n {
		left := strings.Repeat(" ", lipgloss.Width(art[0]))
		if i < len(art) {
			left = art[i]
		}
		if i < len(text) {
			out[i] = left + gap + text[i]
		} else {
			out[i] = strings.TrimRight(left, " ")
		}
	}
	return out
}
