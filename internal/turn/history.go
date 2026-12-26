package turn

import (
	"errors"

	"github.com/michelangelogubinelli/waffle/internal/config"
	"github.com/michelangelogubinelli/waffle/internal/session"
)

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
	return m.Said(), e.opt.Session.Branch(en.ParentID)
}

func (e *Engine) Fork(entryID string) (*session.Session, string, error) {
	en, ok := e.opt.Session.Get(entryID)
	if !ok {
		return nil, "", errors.New("no such entry")
	}
	m, _ := session.DecodeMessage(en)
	s, err := e.opt.Session.Fork(config.DataDir(), en.ParentID)
	return s, m.Said(), err
}
