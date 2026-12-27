package turn

import (
	"context"
	"github.com/minimagate/waffle/internal/live"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/prompt"
	"github.com/minimagate/waffle/internal/session"
)

func latest(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := len(s) - n
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return "…" + s[i:]
}

func (e *Engine) Recap(ctx context.Context) (string, error) {
	msgs := e.opt.Session.Messages()
	if len(msgs) == 0 {
		return "", nil
	}
	m, err := e.opt.Registry.Resolve(ctx, config.HelperTier)
	if err != nil {
		return "", err
	}
	reply, err := m.Complete(ctx, model.Request{
		System:   prompt.Recap,
		Messages: []model.Message{model.UserText("<session>\n" + latest(session.Render(msgs, 400), 40000) + "</session>")},
		Session:  e.opt.Session.ID + "-recap",
		Effort:   lowEffort(m),
	})
	e.addUsage(m, reply.Usage, false)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(reply.Text), nil
}

func (e *Engine) Title(ctx context.Context) (string, error) {
	msgs := e.opt.Session.Messages()
	if len(msgs) == 0 {
		return "", nil
	}
	m, err := e.opt.Registry.Resolve(ctx, config.HelperTier)
	if err != nil {
		return "", err
	}
	reply, err := m.Complete(ctx, model.Request{
		System:   prompt.Title,
		Messages: []model.Message{model.UserText("<session>\n" + latest(session.Render(msgs, 400), 8000) + "</session>")},
		Session:  e.opt.Session.ID + "-title",
		Effort:   lowEffort(m),
	})
	e.addUsage(m, reply.Usage, false)
	if err != nil {
		return "", err
	}
	title, _, _ := strings.Cut(strings.TrimSpace(reply.Text), "\n")
	title = strings.TrimSpace(strings.Trim(title, "\"'`."))
	if title != "" {
		_, err = e.opt.Session.Append(session.Marker, session.MarkerData{Type: session.MarkTitle, Text: title})
		e.setLive(func(r *live.Record) { r.Title = title })
	}
	return title, err
}

func (e *Engine) askPage(ctx context.Context, question, page string) (string, error) {
	m, err := e.opt.Registry.Resolve(ctx, config.HelperTier)
	if err != nil {
		return "", err
	}
	req := model.Request{
		System:   prompt.Page,
		Messages: []model.Message{model.UserText("<page>\n" + page + "\n</page>\n\nQuestion: " + question)},
		Session:  e.opt.Session.ID + "-fetch",
		Effort:   lowEffort(m),
	}
	reply, err := m.Complete(ctx, req)
	e.addUsage(m, reply.Usage, false)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(reply.Text), nil
}

func lowEffort(m *model.Model) string {
	for _, l := range []string{"none", "minimal", "low"} {
		if slices.Contains(m.Facts.Efforts, l) {
			return l
		}
	}
	return ""
}
