package turn

import (
	"errors"
	"strings"

	"github.com/michelangelogubinelli/waffle/internal/client"
	"github.com/michelangelogubinelli/waffle/internal/config"
	"github.com/michelangelogubinelli/waffle/internal/knowledge"
	"github.com/michelangelogubinelli/waffle/internal/session"
)

func recentSessions(cur *session.Session, cwd string) []string {
	list, err := session.List(config.DataDir(), cwd)
	if err != nil {
		return nil
	}
	var out []string
	for _, s := range list {
		if s.ID == cur.ID || s.Title == "" {
			continue
		}
		out = append(out, s.Time.Local().Format("Mon 2 Jan 15:04")+": "+s.Title)
		if len(out) == 3 {
			break
		}
	}
	return out
}

func (e *Engine) Commands() []knowledge.Command { return e.opt.Knowledge.Commands() }

func (e *Engine) Setup() (client.Input, []string, error) {
	made, err := knowledge.Scaffold(e.opt.Knowledge.Repo.Root)
	if err != nil {
		return client.Input{}, made, err
	}
	return client.Parse(e.opt.Knowledge.SetupPrompt(made), e.opt.Cwd), made, nil
}

func (e *Engine) Expand(text string) (string, bool) {
	cmd, _, _ := strings.Cut(strings.TrimSpace(text), " ")
	for _, c := range client.Commands {
		if c == cmd {
			return text, false
		}
	}
	return e.opt.Knowledge.Expand(text)
}

func (e *Engine) Rewind() (session.Rewound, error) {
	if e.Running() {
		return session.Rewound{}, errors.New("waffle is working; press esc first")
	}
	return e.opt.Session.Rewind()
}

func (e *Engine) Branch(entryID string) (string, error) {
	en, ok := e.opt.Session.Get(entryID)
	if !ok {
		return "", errors.New("no such entry")
	}
	m, _ := session.DecodeMessage(en)
	return m.Text(), e.opt.Session.Branch(en.ParentID)
}

func (e *Engine) Fork(entryID string) (*session.Session, string, error) {
	en, ok := e.opt.Session.Get(entryID)
	if !ok {
		return nil, "", errors.New("no such entry")
	}
	m, _ := session.DecodeMessage(en)
	s, err := e.opt.Session.Fork(config.DataDir(), en.ParentID)
	return s, m.Text(), err
}
