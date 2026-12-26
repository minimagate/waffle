package tui

import "strings"

func (m *model) headerBlock() block {
	repo, tier, effort := m.eng.Repo(), m.tierName(), m.eng.Model().Effort
	return func(int) string {
		word, value := m.th.soft.Render, m.th.value.Render
		project := word("project ") + value(repo.Name)
		if repo.Branch != "" {
			project += word(" on branch ") + value(repo.Branch)
		}
		model := word("model ") + value(tier)
		if effort != "" {
			model += word(" with ") + value(effort) + word(" effort")
		}
		lines := []string{m.th.bold.Render("Waffle") + " " + word("v"+m.opt.Version), project, model}
		return indent(strings.Join(lines, "\n"), margin, margin)
	}
}
