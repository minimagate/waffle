package tui

import (
	"strings"

	"github.com/michelangelogubinelli/waffle/internal/memory"
)

type memoryView struct {
	project  string
	user     []string
	notes    []string
	journal  []memory.Entry
	sessions int
	dir      string
}

func (m *model) memoryPage(v memoryView) block {
	return func(w int) string {
		var meta []string
		if n := len(v.user); n > 0 {
			meta = append(meta, plural(n, "note")+" about you")
		}
		if n := len(v.notes); n > 0 {
			meta = append(meta, plural(n, "note")+" about "+v.project)
		}
		if v.sessions > 0 {
			meta = append(meta, plural(v.sessions, "session"))
		}
		head := margin + m.th.soft.Render(markItem) + " " + m.th.bold.Render("Memory") + m.th.faint.Render(" · "+strings.Join(meta, " · "))
		room := w - detailWidth - 1
		var body []string
		section := func(title string, items []string, maxLines int) {
			if len(items) == 0 {
				return
			}
			if len(body) > 0 {
				body = append(body, "")
			}
			body = append(body, m.th.value.Render(title))
			for _, it := range items {
				lines := wrapPlain(it, room-2)
				if maxLines > 0 && len(lines) > maxLines {
					lines = lines[:maxLines]
					lines[maxLines-1] = clip(lines[maxLines-1]+" …", room-2)
				}
				for i, l := range lines {
					lead := "  "
					if i == 0 {
						lead = "· "
					}
					body = append(body, m.th.faint.Render(lead)+m.th.dim.Render(l))
				}
			}
		}
		display := func(notes []string) []string {
			out := make([]string, len(notes))
			for i, n := range notes {
				out[i] = memory.Undated(n)
			}
			return out
		}
		section("About you", display(v.user), 0)
		section("About "+v.project, display(v.notes), 0)
		var recent []string
		for i := len(v.journal) - 1; i >= 0; i-- {
			recent = append(recent, v.journal[i].When+" · "+oneLine(v.journal[i].Text))
		}
		section("Last sessions", recent, 2)
		body = append(body, "", m.th.faint.Render(clip(v.dir, room)))
		return head + "\n" + detail(strings.Join(body, "\n"))
	}
}
