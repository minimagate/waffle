package turn

import (
	"encoding/json"
	"time"

	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/guard"
	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/session"
)

func (e *Engine) Usage() client.Usage {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.usage
}

func (e *Engine) restoreUsage() {
	var u client.Usage
	if json.Unmarshal([]byte(e.opt.Session.LastMarker(session.MarkUsage, "")), &u) == nil {
		e.usage.In, e.usage.Out, e.usage.Cost, e.usage.Context = u.In, u.Out, u.Cost, u.Context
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

func (e *Engine) addJudgeUsage(u guard.Usage) {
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
