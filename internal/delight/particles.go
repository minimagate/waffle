package delight

import (
	"math/rand/v2"
	"strings"
)

type particle struct {
	x, y   float64
	dx, dy float64
	glyph  string
	color  RGB
	life   int
}

type Field struct {
	kind  string
	w, h  int
	parts []particle
	tick  int
}

func NewField(m Moment) *Field {
	k := ""
	switch {
	case m.NewYear():
		k = "fireworks"
	case m.Halloween():
		k = "bats"
	case m.Season() == "winter":
		k = "snow"
	case m.Season() == "spring":
		k = "blossom"
	case m.Season() == "summer":
		k = "sun"
	default:
		k = "leaves"
	}
	return &Field{kind: k}
}

func (f *Field) Kind() string { return f.kind }

func (f *Field) Resize(w, h int) {
	if w == f.w && h == f.h {
		return
	}
	f.w, f.h = w, h
	f.parts = nil
}

func (f *Field) target() int {
	switch f.kind {
	case "snow":
		return f.w * f.h / 14
	case "blossom", "leaves":
		return f.w * f.h / 30
	case "sun":
		return f.w * f.h / 40
	case "bats":
		return f.w * f.h / 60
	}
	return 0
}

func (f *Field) spawn(anywhere bool) particle {
	p := particle{x: rand.Float64() * float64(f.w), y: 0, life: -1}
	if anywhere {
		p.y = rand.Float64() * float64(f.h)
	}
	switch f.kind {
	case "snow":
		p.glyph = []string{"·", "∙", "*", "·"}[rand.IntN(4)]
		p.color = RGB{0xD8, 0xE2, 0xEA}
		p.dy = 0.04 + rand.Float64()*0.05
		p.dx = (rand.Float64() - 0.5) * 0.08
	case "blossom":
		p.glyph = []string{"✿", "·", "❀"}[rand.IntN(3)]
		p.color = palette['p']
		p.dy = 0.03 + rand.Float64()*0.03
		p.dx = 0.05 + rand.Float64()*0.08
	case "leaves":
		p.glyph = []string{"❧", "·", "❦"}[rand.IntN(3)]
		p.color = []RGB{palette['o'], Caramel, Maple}[rand.IntN(3)]
		p.dy = 0.03 + rand.Float64()*0.04
		p.dx = (rand.Float64() - 0.3) * 0.12
	case "sun":
		p.glyph = "·"
		p.color = palette['y']
		p.y = rand.Float64() * float64(f.h)
		p.life = 20 + rand.IntN(40)
	case "bats":
		p.glyph = "ʌ"
		p.color = RGB{0x9B, 0x7B, 0xC8}
		p.y = rand.Float64() * float64(f.h)
		p.dx = 0.2 + rand.Float64()*0.2
		p.x = 0
	}
	return p
}

func (f *Field) Step() {
	f.tick++
	if f.w <= 0 || f.h <= 0 {
		return
	}
	if f.kind == "fireworks" {
		if f.tick%18 == 0 {
			cx, cy := rand.Float64()*float64(f.w), rand.Float64()*float64(f.h)
			c := []RGB{palette['r'], palette['y'], palette['p'], Butter}[rand.IntN(4)]
			for i := 0; i < 8; i++ {
				ang := float64(i) * 0.785
				f.parts = append(f.parts, particle{x: cx, y: cy, dx: cos(ang) * 0.6, dy: sin(ang) * 0.25, glyph: "∗", color: c, life: 10})
			}
		}
	} else {
		first := len(f.parts) == 0
		for len(f.parts) < f.target() {
			f.parts = append(f.parts, f.spawn(first))
		}
	}
	keep := f.parts[:0]
	for _, p := range f.parts {
		p.x += p.dx
		p.y += p.dy
		if p.life > 0 {
			p.life--
		}
		if p.life == 0 || p.y >= float64(f.h) || p.x < 0 || p.x >= float64(f.w) {
			continue
		}
		keep = append(keep, p)
	}
	f.parts = keep
}

func cos(a float64) float64 { return sin(a + 1.5708) }

func sin(a float64) float64 {
	for a > 3.14159 {
		a -= 6.28318
	}
	for a < -3.14159 {
		a += 6.28318
	}
	return a - a*a*a/6 + a*a*a*a*a/120
}

func (f *Field) Render(color bool) []string {
	grid := make([][]string, f.h)
	for y := range grid {
		grid[y] = make([]string, f.w)
		for x := range grid[y] {
			grid[y][x] = " "
		}
	}
	for _, p := range f.parts {
		x, y := int(p.x), int(p.y)
		if y < 0 || y >= f.h || x < 0 || x >= f.w {
			continue
		}
		if f.kind == "sun" && p.life%6 < 3 {
			continue
		}
		if color {
			grid[y][x] = fg(p.color) + p.glyph + reset
		} else {
			grid[y][x] = p.glyph
		}
	}
	out := make([]string, f.h)
	for y := range grid {
		out[y] = strings.Join(grid[y], "")
	}
	return out
}
