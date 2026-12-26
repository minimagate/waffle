package turn

import (
	"context"
	"strings"

	"github.com/michelangelogubinelli/waffle/internal/model"
	"github.com/michelangelogubinelli/waffle/internal/session"
)

const recapPrompt = `The user stepped away from a coding session with Waffle and is coming back. Write the recap they see first: plain text, no markdown, at most 60 words, addressed to them as "you".

Start with "You're" and say what they are working on and where it stands. Then, if there is a clear next step, a sentence starting with "Next," that names it. Use the real names, files and decisions from the session. No greeting, no filler.`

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
		Messages: []model.Message{model.UserText("<session>\n" + session.Clip(session.Render(msgs, 400), 40000) + "</session>")},
		Session:  e.opt.Session.ID + "-recap",
		Effort:   lowEffort(m),
	})
	e.addUsage(m, reply.Usage, false)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(reply.Text), nil
}
