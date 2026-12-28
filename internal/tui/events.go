package tui

import (
	"encoding/json"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/minimagate/waffle/internal/agent"
	"github.com/minimagate/waffle/internal/client"
)

type liveAgent struct {
	name  string
	title string
	start time.Time
	steps int
	last  *client.Call
	hue   int
}

type liveTurn struct {
	working    bool
	blocked    bool
	compacting bool
	replying   bool
	at         time.Time
	base       client.Usage
	verb       string
	todo       string
	outChars   int
	stream     strings.Builder
	view       liveView
	reason     strings.Builder
	tools      map[string]*client.Call
	order      []string
	agents     map[string]*liveAgent
	agentOrder []string
}

func (l *liveTurn) dropTool(id string) {
	delete(l.tools, id)
	l.order = removeID(l.order, id)
}

func removeID(ids []string, id string) []string {
	out := ids[:0]
	for _, o := range ids {
		if o != id {
			out = append(out, o)
		}
	}
	return out
}

func addUniqueID(ids []string, id string) []string {
	for _, o := range ids {
		if o == id {
			return ids
		}
	}
	return append(ids, id)
}

func clean(ev client.Event) client.Event {
	delta := ev.Kind == client.TextDelta || ev.Kind == client.ReasoningDelta
	ev.Text = sanitize(ev.Text, !delta)
	ev.Reason = sanitize(ev.Reason, true)
	ev.Title = sanitize(ev.Title, true)
	if ev.Call != nil {
		c := *ev.Call
		c.Args = cleanJSON(c.Args)
		ev.Call = &c
	}
	if ev.Result != nil {
		r := *ev.Result
		r.Content, r.Diff = sanitize(r.Content, true), sanitizeDiff(r.Diff)
		ev.Result = &r
	}
	return ev
}

func (m *model) onEvent(ev client.Event) tea.Cmd {
	ev = clean(ev)
	if ev.Agent != "" {
		return m.onAgentEvent(ev)
	}
	l := &m.live
	switch ev.Kind {
	case client.TurnStart:
		m.recap = recapState{}
		l.working, l.blocked, l.compacting = true, false, false
		l.at, l.base, l.outChars = time.Now(), m.eng.Usage(), 0
		l.verb = pickVerb(l.verb)
		m.seen()
		if ev.Text != "" {
			m.echo(ev.Text)
		}
		return m.askTitle()
	case client.Steered:
		m.flushText()
		if ev.Text != "" {
			m.echo(ev.Text)
		}
	case client.TextDelta:
		if l.stream.Len() == 0 {
			m.flushReasoning()
		}
		l.outChars += len(ev.Text)
		l.stream.WriteString(ev.Text)
		m.printParagraphs()
	case client.ReasoningDelta:
		if l.stream.Len() > 0 {
			m.flushText()
		}
		l.outChars += len(ev.Text)
		l.reason.WriteString(ev.Text)
	case client.ToolStart:
		m.flushText()
		if ev.Call.Name == "todo" {
			l.todo = activeTodo(ev.Call.Args)
		}
		if ev.Call.Name != "agent" {
			l.tools[ev.Call.ID] = ev.Call
			l.order = addUniqueID(l.order, ev.Call.ID)
		}
	case client.ToolEnd:
		l.dropTool(ev.Call.ID)
		if ev.Call.Name == "agent" {
			if ev.Result.IsError {
				m.print(m.errorBlock("Agent failed: " + ev.Result.Content))
			}
			return nil
		}
		m.print(m.toolBlock(ev.Call, ev.Result))
		m.lastFull = m.fullBlock(ev.Result.Content)
		if ev.Result.Diff != "" {
			m.lastFull = m.diffBlock(ev.Result.Diff, argPath(ev.Call.Args))
		}
	case client.CallBlocked:
		m.flushText()
		l.dropTool(ev.Call.ID)
		hook := ev.Result != nil && ev.Result.By == "hook"
		if !hook {
			l.blocked = true
			m.term.block = "Blocked " + m.callText(ev.Call) + ": " + ev.Reason
		}
		m.print(m.blockedBlock(ev.Call, ev.Reason, hook, true))
	case client.Notice, client.Retrying:
		m.flushText()
		l.compacting = false
		m.print(m.noteBlock(upperFirst(ev.Text)))
	case client.Compacting:
		l.compacting = true
	case client.BackgroundDone:
		m.print(m.noteBlock("Background finished (" + ev.Reason + "): " + ev.Text))
	case client.TurnEnd:
		m.recap = recapState{idle: time.Now()}
		m.files.paths = nil
		m.flushText()
		l.working, l.compacting, l.todo = false, false, ""
		l.tools, l.order = map[string]*client.Call{}, nil
		if ev.End == client.EndCancelled {
			l.blocked, m.term.block = false, ""
		}
		if len(m.sent) == 0 && len(l.agents) == 0 {
			m.pastes.byTag = nil
		}
		m.turnEnded(ev.End, ev.Err)
		switch ev.End {
		case client.EndError:
			m.print(m.errorBlock(errText(ev.Err)))
		case client.EndCancelled:
			m.print(m.doneBlock(time.Since(l.at), true))
		case client.EndDone:
			m.print(m.doneBlock(time.Since(l.at), false))
		}
		if m.returned > 0 {
			m.print(m.noteBlock(plural(m.returned, "unsent message") + " back in the prompt"))
			m.returned = 0
		}
		if !m.focused {
			body := "Done in " + m.eng.Repo().Name
			if ev.End == client.EndError {
				body = "Stopped with an error"
			} else if ev.End == client.EndBlocked {
				body = "Stopped by the guard"
			}
			return tea.Notify("Waffle", body)
		}
	}
	return nil
}

func (m *model) onAgentEvent(ev client.Event) tea.Cmd {
	l := &m.live
	switch ev.Kind {
	case client.AgentStart:
		a := &liveAgent{name: ev.Agent, title: agentTitle(ev), start: time.Now(), hue: l.freeHue(len(m.th.hues))}
		l.agents[ev.Child] = a
		l.agentOrder = addUniqueID(l.agentOrder, ev.Child)
		m.print(m.sentBlock(a))
		return m.agentStatus(ev.Child, a, tea.ProgramStateWorking, "")
	case client.ToolStart:
		if a, ok := l.agents[ev.Child]; ok {
			a.steps++
			a.last = ev.Call
			return m.agentStatus(ev.Child, a, tea.ProgramStateWorking, m.toolTitle(ev.Call.Name)+" "+sanitize(client.Summary(ev.Call.Name, ev.Call.Args), true))
		}
	case client.Notice, client.Retrying:
		m.print(m.noteBlock(agent.DisplayName(ev.Agent) + ": " + ev.Text))
	case client.CallBlocked:
		m.print(m.blockedBlock(ev.Call, agent.DisplayName(ev.Agent)+": "+ev.Reason, ev.Result != nil && ev.Result.By == "hook", false))
	case client.AgentEnd:
		a := l.agents[ev.Child]
		if a == nil {
			a = &liveAgent{name: ev.Agent, title: agentTitle(ev), start: time.Now()}
		}
		delete(l.agents, ev.Child)
		l.agentOrder = removeID(l.agentOrder, ev.Child)
		ok := ev.Err == nil && ev.End == client.EndDone
		hasText := strings.TrimSpace(ev.Text) != ""
		m.print(m.agentDoneBlock(a, time.Since(a.start), ok, hasText))
		if hasText {
			m.lastFull = m.agentAnswerBlock(a, ev.Text)
		}
		return m.agentStatus(ev.Child, a, tea.ProgramStateClear, "")
	}
	return nil
}

func agentTitle(ev client.Event) string {
	if t := strings.TrimSpace(ev.Title); t != "" {
		return t
	}
	return firstLine(ev.Text)
}

func (m *model) flushReasoning() {
	t := strings.TrimSpace(m.live.reason.String())
	m.live.reason.Reset()
	if t == "" || m.opt.Thinking == 0 {
		return
	}
	m.print(m.thoughtBlock(t, m.opt.Thinking))
	m.lastFull = m.thoughtBlock(t, 0)
}

func (m *model) recordSent(text, raw string) {
	key := strings.TrimSpace(sanitize(text, true))
	m.sent[key] = append(m.sent[key], raw)
}

func (m *model) popSent(text string) (string, bool) {
	key := strings.TrimSpace(sanitize(text, true))
	q := m.sent[key]
	if len(q) == 0 {
		return key, false
	}
	raw := q[0]
	if len(q) == 1 {
		delete(m.sent, key)
	} else {
		m.sent[key] = q[1:]
	}
	return raw, true
}

func (m *model) peekSent(text string) string {
	key := strings.TrimSpace(sanitize(text, true))
	if q := m.sent[key]; len(q) > 0 {
		return q[0]
	}
	return text
}

func (m *model) echo(text string) {
	raw, _ := m.popSent(text)
	m.print(m.userBlock(raw))
}

func activeTodo(args json.RawMessage) string {
	var in struct {
		Items []struct{ Text, Status string } `json:"items"`
	}
	_ = json.Unmarshal(args, &in)
	for _, it := range in.Items {
		if it.Status == "active" {
			return oneLine(it.Text)
		}
	}
	return ""
}

func (m *model) flushText() {
	m.flushReasoning()
	if t := strings.TrimSpace(m.live.stream.String()); t != "" {
		m.printReply(t)
	}
	m.live.stream.Reset()
	m.live.view = liveView{}
	m.live.outChars = 0
	m.live.replying = false
}

func (m *model) printReply(text string) {
	m.print(m.replyBlock(text, !m.live.replying))
	m.live.replying = true
}

func fenceMarker(line string) (byte, int) {
	if len(line) < 3 {
		return 0, 0
	}
	ch := line[0]
	if ch != '`' && ch != '~' {
		return 0, 0
	}
	n := 0
	for n < len(line) && line[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0
	}
	return ch, n
}

func (m *model) printParagraphs() {
	s := m.live.stream.String()
	cut := -1
	var fenceChar byte
	fenceLen := 0
	for i := 0; i < len(s); {
		j := strings.IndexByte(s[i:], '\n')
		if j < 0 {
			break
		}
		line := strings.TrimSpace(s[i : i+j])
		i += j + 1
		if ch, n := fenceMarker(line); ch != 0 {
			if fenceLen == 0 {
				fenceChar, fenceLen = ch, n
			} else if ch == fenceChar && n >= fenceLen && strings.TrimSpace(line[n:]) == "" {
				fenceChar, fenceLen = 0, 0
			}
		}
		if fenceLen == 0 && line == "" {
			cut = i
		}
	}
	if cut <= 0 {
		return
	}
	if t := strings.TrimSpace(s[:cut]); t != "" {
		m.printReply(t)
	}
	rest := s[cut:]
	m.live.stream.Reset()
	m.live.stream.WriteString(rest)
	m.live.view = liveView{}
}

func (l *liveTurn) freeHue(n int) int {
	used := make([]int, n)
	for _, a := range l.agents {
		used[a.hue%n]++
	}
	h := 0
	for i := range used {
		if used[i] < used[h] {
			h = i
		}
	}
	return h
}
