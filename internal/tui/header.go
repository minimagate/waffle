package tui

import (
	"strings"
	"time"
)

func (m *model) headerBlock() block {
	text := m.header(m.th.bold.Render("Waffle"))
	return func(int) string { return text }
}

func (m *model) header(name string) string {
	repo, tier, effort := m.eng.Repo(), m.tierName(), m.eng.Model().Effort
	word, value := m.th.soft.Render, m.th.value.Render
	project := word("project ") + value(repo.Name)
	if repo.Branch != "" {
		project += word(" on branch ") + value(repo.Branch)
	}
	model := word("model ") + value(tier)
	if effort != "" {
		model += word(" with ") + value(effort) + word(" effort")
	}
	lines := []string{m.th.glyph.Render(waffleGlyph) + " " + name + " " + word("v"+m.opt.Version), "  " + project, "  " + model}
	return indent(strings.Join(lines, "\n"), margin, margin)
}

const waffleGlyph = "▦"

const introShimmer = 4400 * time.Millisecond

func (m *model) shimmering() bool { return m.intro && time.Since(m.introAt) < introShimmer }

func (m *model) liveHeader() string {
	if !m.shimmering() {
		return m.header(m.th.bold.Render("Waffle"))
	}
	return m.header(m.shimmer("Waffle", m.introAt))
}
