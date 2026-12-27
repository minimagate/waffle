package tui

import (
	"strings"
	"time"
)

func (m *model) headerBlock() block {
	return func(w int) string { return m.withGreeting(m.header(m.th.bold.Render("Waffle"), w), 1, w) }
}

func (m *model) header(name string, w int) string {
	repo, tier, effort := m.eng.Repo(), m.tierName(), m.eng.Model().Effort
	word, value := m.th.soft.Render, m.th.value.Render
	room := max(10, w-14)
	project := word("Project ") + value(repo.Name)
	if repo.Branch != "" {
		project += word(" on branch ") + value(repo.Branch)
	}
	model := word("Model ") + value(tier)
	if effort != "" {
		model += word(" with ") + value(effort) + word(" effort")
	}
	lines := beside(waffleArt, []string{"", clip(name+" "+word("v"+m.opt.Version), room), clip(project, room), clip(model, room)}, "  ")
	return indent(strings.Join(lines, "\n"), margin+" ", margin+" ")
}

const introShimmer = 4400 * time.Millisecond

func (m *model) shimmering() bool { return m.intro && time.Since(m.introAt) < introShimmer }

func (m *model) liveHeader() string {
	name := m.th.bold.Render("Waffle")
	if m.shimmering() {
		name = m.shimmer("Waffle", m.introAt)
	}
	return m.withGreeting(m.header(name, m.width), float64(time.Since(m.saying.at))/float64(sayingFade), m.width)
}
