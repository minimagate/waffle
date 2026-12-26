package delight

import (
	"fmt"
	"strings"
)

type RGB struct{ R, G, B uint8 }

func (c RGB) Hex() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

var (
	Butter  = RGB{0xF3, 0xE3, 0xA8}
	Caramel = RGB{0xD9, 0xA4, 0x41}
	Maple   = RGB{0x8B, 0x5A, 0x2B}
)

var palette = map[byte]RGB{
	'g': Caramel,
	'c': {0xF0, 0xC4, 0x6A},
	'd': Maple,
	'b': Butter,
	's': {0xA8, 0x55, 0x1E},
	'r': {0xC8, 0x2A, 0x36},
	'w': {0xF2, 0xEE, 0xE6},
	'm': {0xF1, 0xE6, 0xB8},
	'v': {0x8E, 0x94, 0x9A},
	'x': {0x5E, 0x3A, 0x1C},
	'z': {0x33, 0x22, 0x14},
	'k': {0x2A, 0x2A, 0x2A},
	'p': {0xF2, 0xA6, 0xC0},
	'o': {0xE0, 0x7A, 0x2E},
	'y': {0xF6, 0xD3, 0x5B},
	'H': {0xF7, 0xD7, 0x8C},
	'T': {0xE3, 0xA9, 0x4C},
	'P': {0xAE, 0x6E, 0x2A},
	'Q': {0x8A, 0x52, 0x1E},
	'F': {0xA0, 0x62, 0x2A},
	'R': {0x74, 0x45, 0x1F},
	'S': {0x9C, 0x3A, 0x0A},
	'L': {0xFF, 0xCF, 0x8F},
	'U': {0xE8, 0xC4, 0x5C},
	'K': {0x1E, 0x14, 0x0C},
}

type Sprite struct {
	Pixels []string
}

func (s Sprite) Width() int {
	w := 0
	for _, r := range s.Pixels {
		w = max(w, len(r))
	}
	return w
}

func (s Sprite) Rows() int { return (len(s.Pixels) + 1) / 2 }

func (s Sprite) at(x, y int) byte {
	if y < 0 || y >= len(s.Pixels) || x < 0 || x >= len(s.Pixels[y]) {
		return '.'
	}
	return s.Pixels[y][x]
}

func fg(c RGB) string { return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", c.R, c.G, c.B) }
func bg(c RGB) string { return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", c.R, c.G, c.B) }

const reset = "\x1b[0m"

func (s Sprite) Lines() []string {
	w := s.Width()
	var out []string
	for row := 0; row < s.Rows(); row++ {
		var sb strings.Builder
		for x := 0; x < w; x++ {
			top := s.at(x, row*2)
			bot := s.at(x, row*2+1)
			tc, tok := palette[top]
			bc, bok := palette[bot]
			switch {
			case !tok && !bok:
				sb.WriteString(" ")
			case tok && !bok:
				sb.WriteString(fg(tc) + "▀" + reset)
			case !tok && bok:
				sb.WriteString(fg(bc) + "▄" + reset)
			default:
				sb.WriteString(fg(tc) + bg(bc) + "▀" + reset)
			}
		}
		out = append(out, sb.String())
	}
	return out
}

func (s Sprite) Plain() []string {
	rows := s.Rows()
	out := make([]string, rows)
	plain := []string{" ┌┬┬┬┐ ", " ├┼┼┼┤ ", " └┴┴┴┘ "}
	for i := range out {
		j := i - (rows - len(plain))
		if j >= 0 && j < len(plain) {
			out[i] = plain[j]
		} else {
			out[i] = strings.Repeat(" ", 7)
		}
	}
	return out
}

func overlay(base []string, layer []string) []string {
	out := make([]string, max(len(base), len(layer)))
	for y := range out {
		var b, l string
		if y < len(base) {
			b = base[y]
		}
		if y < len(layer) {
			l = layer[y]
		}
		w := max(len(b), len(l))
		row := []byte(strings.Repeat(".", w))
		copy(row, b)
		for x := 0; x < len(l); x++ {
			if l[x] != '.' {
				row[x] = l[x]
			}
		}
		out[y] = string(row)
	}
	return out
}

func recolor(rows []string, from, to byte) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = strings.ReplaceAll(r, string(from), string(to))
	}
	return out
}

var waffleBody = []string{
	"............",
	"............",
	".dddddddddd.",
	".dcgdcgdcgd.",
	".dggdggdggd.",
	".dddddddddd.",
	".dcgdcgdcgd.",
	".dggdggdggd.",
}

var butterPat = []string{
	"............",
	"............",
	"............",
	"....bbb.....",
	"............",
}

var hat = []string{
	"........w...",
	"......rrr...",
	".....rrrrr..",
	"....wwwwwww.",
}

var moon = []string{
	"..........m.",
	"...........m",
	"..........m.",
}

var steam = [][]string{
	{"...v...v....", "....v...v..."},
	{"....v...v...", "...v...v...."},
}

var syrup = []string{
	"............",
	"............",
	"..ssss......",
	"..s..s.ss...",
	"..s....s....",
	"............",
	".......s....",
}

var smoke = []string{
	".........v..",
	"........v...",
}

type Variant struct {
	Hat, Moon, Syrup, Burnt, Steam bool
	Frame                          int
}

func Waffle(v Variant) Sprite {
	rows := append([]string(nil), waffleBody...)
	if v.Burnt {
		rows = recolor(recolor(recolor(rows, 'g', 'x'), 'c', 'x'), 'd', 'z')
		rows = overlay(rows, smoke)
	} else {
		rows = overlay(rows, butterPat)
	}
	if v.Syrup {
		rows = overlay(rows, syrup)
	}
	if v.Steam && !v.Burnt {
		rows = overlay(rows, steam[v.Frame%2])
	}
	if v.Moon {
		rows = overlay(rows, moon)
	}
	if v.Hat {
		rows = overlay(rows, hat)
	}
	return Sprite{Pixels: rows}
}

var cookFrames = [][]string{
	{"dgdg", "gdgd"},
	{"gdgd", "dgdg"},
	{"cgdg", "gdgc"},
	{"gdgc", "cgdg"},
}

func Cooking(frame int) Sprite {
	return Sprite{Pixels: cookFrames[frame%len(cookFrames)]}
}

func EndSprite(kind string) Sprite {
	switch kind {
	case "syrup":
		return Sprite{Pixels: []string{"sgsg", "gdgd"}}
	case "burnt":
		return Sprite{Pixels: []string{"zxzx", "xzxz"}}
	}
	return Cooking(0)
}
