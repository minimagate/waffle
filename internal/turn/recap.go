package turn

import (
	"context"
	"github.com/michelangelogubinelli/waffle/internal/prompt"
	"strings"
	"unicode/utf8"

	"github.com/michelangelogubinelli/waffle/internal/model"
	"github.com/michelangelogubinelli/waffle/internal/session"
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
	m, err := e.opt.Registry.Resolve(ctx, "butter")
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
