package turn

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/michelangelogubinelli/waffle/internal/model"
	"github.com/michelangelogubinelli/waffle/internal/session"
)

const recapPrompt = `The user stepped away from a coding session and is coming back. Catch them up the way a chill teammate would at their desk: easy, warm and short.

Write one or two short sentences, at most 40 words, plain text with no markdown. Start with "You were" and say in everyday words what they were doing and how far it got. If there is an obvious next step, end with a sentence starting "Next," that names it.

Talk about the work, not the machinery: no file paths, flags, version numbers or tool names unless one is the point. No greeting, no filler, no emoji, no em or en dashes.`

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
		System:   recapPrompt,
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
