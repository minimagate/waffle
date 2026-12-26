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
	for _, en := range e.opt.Session.All() {
		if en.Kind != session.Marker {
			continue
		}
		var md session.MarkerData
		if err := json.Unmarshal(en.Data, &md); err != nil || md.Type != "usage" {
			continue
		}
		var u client.Usage
		if json.Unmarshal([]byte(md.Text), &u) == nil {
			e.usage.In, e.usage.Out, e.usage.Cost = u.In, u.Out, u.Cost
		}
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
		e.usage.LastIn = u.In
	}
	snap := e.usage
	e.mu.Unlock()
	e.emit(client.Event{Kind: client.UsageUpdate, Usage: &snap})
}

func (e *Engine) AddJudgeUsage(u guard.Usage) {
	e.mu.Lock()
	e.usage.In += u.Usage.In
	e.usage.Out += u.Usage.Out
	e.usage.Cost += u.Cost
	snap := e.usage
	e.mu.Unlock()
	e.emit(client.Event{Kind: client.UsageUpdate, Usage: &snap})
}

func (e *Engine) saveUsage() {
	e.mu.Lock()
	u := e.usage
	e.mu.Unlock()
	b, _ := json.Marshal(u)
	_, _ = e.opt.Session.Append(session.Marker, session.MarkerData{Type: "usage", Text: string(b)})
}
