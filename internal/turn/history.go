package turn

import (
	"errors"

	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/session"
)

func (e *Engine) Rewind() (session.Rewound, error) {
	if e.Running() {
		return session.Rewound{}, errors.New("waffle is working; press esc first")
	}
	r, err := e.opt.Session.Rewind()
	if err == nil {
		e.mu.Lock()
		e.usage.Context = 0
		e.lastBlocked = nil
		e.mu.Unlock()
	}
	return r, err
}

func (e *Engine) Branch(entryID string) (string, error) {
	if e.Running() {
		return "", errors.New("waffle is working; press esc first")
	}
	en, ok := e.opt.Session.Get(entryID)
	if !ok {
		return "", errors.New("no such entry")
	}
	m, _ := session.DecodeMessage(en)
	err := e.opt.Session.Branch(en.ParentID)
	if err == nil {
		e.mu.Lock()
		e.usage.Context = 0
		e.lastBlocked = nil
		e.mu.Unlock()
	}
	return m.Said(), err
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
