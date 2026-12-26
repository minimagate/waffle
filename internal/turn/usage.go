package turn

import (
	"encoding/json"
	"time"

	"github.com/michelangelogubinelli/waffle/internal/client"
	"github.com/michelangelogubinelli/waffle/internal/guard"
	"github.com/michelangelogubinelli/waffle/internal/model"
	"github.com/michelangelogubinelli/waffle/internal/session"
)

func (e *Engine) Usage() client.Usage {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.usage
}

func (e *Engine) restoreUsage() {
	var u client.Usage
	if json.Unmarshal([]byte(e.opt.Session.LastMarker(session.MarkUsage, "")), &u) == nil {
		e.usage.In, e.usage.Out, e.usage.Cost = u.In, u.Out, u.Cost
	}
}

func (e *Engine) addUsage(m *model.Model, u model.Usage, contextTokens bool) {
	cost := m.Facts.Cost(u, time.Now())
	e.mu.Lock()
	e.usage.In += u.In
	e.usage.Out += u.Out
	e.usage.Cost += cost
	if contextTokens {
		e.usage.Context = u.In + u.Out
	}
	e.mu.Unlock()
}

func (e *Engine) AddJudgeUsage(u guard.Usage) {
	e.mu.Lock()
	e.usage.In += u.Usage.In
	e.usage.Out += u.Usage.Out
	e.usage.Cost += u.Cost
	e.mu.Unlock()
}

func (e *Engine) saveUsage() {
	e.mu.Lock()
	u := e.usage
	e.mu.Unlock()
	b, _ := json.Marshal(u)
	_, _ = e.opt.Session.Append(session.Marker, session.MarkerData{Type: session.MarkUsage, Text: string(b)})
}
