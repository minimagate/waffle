package tui

import (
	"image/color"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

const workFrame = 80 * time.Millisecond

var verbs = []string{
	"Sifting the flour", "Cracking the eggs", "Melting the butter", "Whisking the batter",
	"Folding in the egg whites", "Resting the batter", "Heating the iron", "Greasing the iron",
	"Pouring the batter", "Closing the lid", "Waiting for the steam", "Crisping the edges",
	"Browning the squares", "Lifting the lid", "Buttering the pockets", "Warming the maple",
	"Drizzling the syrup", "Caramelizing the sugar", "Whipping the cream", "Adding berries",
	"Dusting with sugar", "Stacking the waffles",
}

func pickVerb(last string) string {
	for {
		v := verbs[rand.IntN(len(verbs))]
		if v != last {
			return v
		}
	}
}

var spinFrames = []string{"·", "✢", "✳", "✶", "✻", "✽", "✻", "✶", "✳", "✢"}

func (m *model) phase() string {
	switch {
	case m.live.compacting:
		return "Compacting"
	case m.live.todo != "":
		return clip(m.live.todo, max(12, m.width-40))
	}
	return m.live.verb
}

func (m *model) spinner(since time.Time) string {
	i := int(time.Since(since)/(120*time.Millisecond)) % len(spinFrames)
	return m.th.soft.Render(spinFrames[i])
}

func (m *model) shimmer(word string, since time.Time) string {
	base, glint := 0x99, 0xd6
	if !m.th.dark {
		base, glint = 0x6b, 0x2e
	}
	runes := []rune(word)
	const period, sigma = 2200 * time.Millisecond, 1.6
	t := float64(time.Since(since)%period) / float64(period)
	pos := -4 + t*float64(len(runes)+8)
	var b strings.Builder
	for i, r := range runes {
		d := float64(i) - pos
		k := math.Exp(-d * d / (2 * sigma * sigma))
		v := uint8(math.Round(float64(base) + float64(glint-base)*k))
		b.WriteString(lipgloss.NewStyle().Foreground(color.RGBA{v, v, v, 0xff}).Render(string(r)))
	}
	return b.String()
}

func (m *model) workingLine() string {
	u := m.eng.Usage()
	out := u.Out - m.live.base.Out + m.live.outChars/4
	sep := m.th.faint.Render(" · ")
	items := []string{
		m.shimmer(m.phase()+"…", m.live.at),
		m.th.soft.Render(elapsed(time.Since(m.live.at))),
		m.th.soft.Render("↓ " + human(out) + " tokens"),
	}
	if m.live.working {
		items = append(items, m.th.faint.Render("esc to interrupt"))
	}
	for len(items) > 1 && lipgloss.Width(strings.Join(items, sep)) > m.width-6 {
		items = items[:len(items)-1]
	}
	return margin + m.spinner(m.live.at) + " " + strings.Join(items, sep)
}
