package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/minimagate/waffle/internal/agent"
	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/session"
	"github.com/minimagate/waffle/internal/tool"
)

type agentRun struct {
	id      string
	def     agent.Definition
	title   string
	task    string
	child   *session.Session
	env     *tool.Env
	tools   *tool.Set
	offered *tool.Set
	system  string
	context string
	route   string
	model   *model.Model

	turn    sync.Mutex
	mu      sync.Mutex
	inbox   []model.Block
	active  bool
	cancel  context.CancelFunc
	stopped bool
}

func (a *agentRun) push(text string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.active {
		return false
	}
	a.inbox = append(a.inbox, model.Block{Type: model.Text, Text: text})
	return true
}

func (a *agentRun) take(final bool) []model.Block {
	a.mu.Lock()
	defer a.mu.Unlock()
	in := a.inbox
	a.inbox = nil
	if final && len(in) == 0 {
		a.active = false
	}
	return in
}

func (a *agentRun) stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.stopped = true
	if a.cancel != nil {
		a.cancel()
	}
}

func (e *Engine) agentDone(a *agentRun, answer string, err error) {
	if e.bg.Err() != nil {
		return
	}
	a.mu.Lock()
	stopped := a.stopped
	a.mu.Unlock()
	if stopped {
		return
	}
	text := fmt.Sprintf("<waffle>The %s agent (%s) finished. Its answer, for you to check and relay:\n\n%s</waffle>", a.def.Name, a.id, answer)
	if err != nil {
		text = fmt.Sprintf("<waffle>The %s agent (%s) stopped: %v\n\n%s</waffle>", a.def.Name, a.id, err, answer)
	}
	e.deliver(text)
}

func (e *Engine) Agents() []agent.Definition { return e.opt.Agents.List() }

func (e *Engine) Jobs() []tool.Job { return e.jobs.List("") }

func (e *Engine) StopJob(id string) ([]tool.Job, error) {
	var stopped []tool.Job
	if id == "" {
		stopped = e.jobs.StopAll()
	} else {
		job, err := e.jobs.Stop(id, "")
		if err != nil {
			return nil, err
		}
		stopped = []tool.Job{job}
	}
	if len(stopped) > 0 {
		var lines []string
		for _, j := range stopped {
			lines = append(lines, "- "+j.ID+": "+j.Label)
		}
		e.note("<waffle>The user stopped these jobs:\n" + strings.Join(lines, "\n") + "</waffle>")
	}
	return stopped, nil
}

func (e *Engine) spawn(ctx context.Context, input json.RawMessage) tool.Result {
	callID := tool.CallID(ctx)
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Task        string `json:"task"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return tool.Errorf("invalid arguments: %v", err)
	}
	def, ok := e.opt.Agents.Get(in.Name)
	if !ok {
		var avail []string
		for _, d := range e.opt.Agents.List() {
			avail = append(avail, "- "+d.Name+": "+d.Description)
		}
		return tool.Errorf("no agent named %q. These are the only agents; pass one of their names exactly, or do the work yourself:\n%s", in.Name, strings.Join(avail, "\n"))
	}
	a, err := e.newAgentRun(ctx, def, in.Description, in.Task, callID)
	if err != nil {
		return tool.Errorf("%s: %v", def.Name, err)
	}
	brief := in.Task
	if def.Context == "fork" {
		brief = agent.ForkTask(in.Task)
	}
	if e.opt.Headless {
		answer, err := e.drive(ctx, a, brief, callID)
		if err != nil {
			return tool.Errorf("%s (%s): %v", def.Name, a.id, err)
		}
		return tool.Result{Content: tool.Clip(answer) + fmt.Sprintf("\n\n[%s is done; send it a follow-up with jobs and it keeps what it learned]", a.id)}
	}
	e.mu.Lock()
	if e.isClosed {
		e.mu.Unlock()
		return tool.Errorf("%s: engine is closing", def.Name)
	}
	a.mu.Lock()
	a.active = true
	a.stopped = false
	a.mu.Unlock()
	e.agents.Add(1)
	e.mu.Unlock()
	go func() {
		defer e.agents.Done()
		answer, err := e.drive(e.bg, a, brief, callID)
		e.agentDone(a, answer, err)
	}()
	return tool.Result{Content: fmt.Sprintf("Started the %s agent as %s in the background; the user can see it working. Its answer will come to you as a message when it finishes. With jobs you can send it a correction or more context while it works, or stop it. Go on with anything that does not depend on it, or end your turn with one short line at most.", def.Name, a.id)}
}

func (e *Engine) background(a *agentRun, text, callID string) bool {
	e.mu.Lock()
	if e.isClosed {
		e.mu.Unlock()
		return false
	}
	e.agents.Add(1)
	e.mu.Unlock()
	go func() {
		defer e.agents.Done()
		answer, err := e.drive(e.bg, a, text, callID)
		e.agentDone(a, answer, err)
	}()
	return true
}

func (e *Engine) newAgentRun(ctx context.Context, def agent.Definition, title, task, callID string) (*agentRun, error) {
	fork := def.Context == "fork"
	tier := def.ModelName()
	m := e.Model()
	if def.Model == "" {
		tier = m.Tier
		if tier == "" {
			tier = m.Slug
		}
	} else {
		var err error
		if m, err = e.opt.Registry.Resolve(ctx, tier); err != nil {
			return nil, err
		}
	}
	parent := e.opt.Session
	child, err := session.Create(config.Dir(), session.Meta{Cwd: e.env.Cwd(), Repo: e.opt.Knowledge.Repo.Name, Agent: def.Name, Parent: parent.ID, Tier: tier})
	if err != nil {
		return nil, err
	}
	_, _ = parent.Append(session.Marker, session.MarkerData{Type: session.MarkAgent, Text: def.Name, Child: child.ID})
	e.loadExternal(ctx)
	tools := e.toolSet().Without("agent", "memory", "recall", "worktree")
	if len(def.Tools) > 0 {
		tools = tools.Only(def.Tools)
	}
	if len(def.Disallowed) > 0 {
		tools = tools.Without(def.Disallowed...)
	}
	system, lead := def.Prompt(e.opt.Knowledge), agent.Context(e.opt.Knowledge, e.env.Cwd(), e.scratch)
	var offered *tool.Set
	route := parent.ID + "-" + def.Name
	if fork {
		route = parent.ID
		system, lead, offered = e.prompt, e.context, e.toolSet()
		stripped := map[string]bool{}
		for _, msg := range e.opt.Session.Messages() {
			if msg.Role == model.Assistant && slices.ContainsFunc(msg.Blocks, func(b model.Block) bool { return b.CallID == callID }) {
				var keep []model.Block
				for _, b := range msg.Blocks {
					if b.Type == model.ToolCall {
						stripped[b.CallID] = true
						continue
					}
					keep = append(keep, b)
				}
				msg.Blocks = keep
				if len(keep) == 0 {
					continue
				}
			} else if msg.Role == model.User && len(stripped) > 0 {
				var keep []model.Block
				for _, b := range msg.Blocks {
					if b.Type == model.ToolResult && stripped[b.CallID] {
						continue
					}
					keep = append(keep, b)
				}
				msg.Blocks = keep
				if len(keep) == 0 {
					continue
				}
			}
			_, _ = child.AppendMessage(msg)
		}
	}
	a := &agentRun{def: def, title: title, task: task, child: child, tools: tools, offered: offered, system: system, context: lead, route: route, model: m}
	a.id = e.jobs.Add(def.Name+"-", tool.Job{Kind: tool.JobAgent, Label: def.Name + ": " + title}, a.stop, func(ctx context.Context, text string) tool.Result {
		return e.sendAgent(ctx, a, text)
	})
	env := e.newEnv(child)
	env.Snapshot = e.snapshot
	env.SetCwd(e.env.Cwd())
	env.Owner = a.id
	env.OnBgDone = func(bd tool.BackgroundDone) {
		a.push(backgroundNote(bd))
	}
	env.Agent = nil
	a.env = env
	e.mu.Lock()
	e.children = append(e.children, child)
	e.mu.Unlock()
	return a, nil
}

func (e *Engine) sendAgent(ctx context.Context, a *agentRun, text string) tool.Result {
	note := "<waffle>Waffle, which gave you this task, adds:\n" + text + "</waffle>"
	a.mu.Lock()
	if a.active {
		a.inbox = append(a.inbox, model.Block{Type: model.Text, Text: note})
		a.mu.Unlock()
		return tool.Result{Content: fmt.Sprintf("Sent to %s; it reads it at its next step.", a.id)}
	}
	a.active = true
	a.stopped = false
	a.mu.Unlock()
	if e.opt.Headless {
		answer, err := e.drive(ctx, a, note, tool.CallID(ctx))
		if err != nil {
			return tool.Errorf("%s: %v", a.id, err)
		}
		return tool.Result{Content: tool.Clip(answer)}
	}
	if !e.background(a, note, tool.CallID(ctx)) {
		a.mu.Lock()
		a.active = false
		a.mu.Unlock()
		return tool.Errorf("%s: engine is closing", a.id)
	}
	return tool.Result{Content: fmt.Sprintf("%s picked up your message and is working again in the background, with everything it learned before. Its answer will come to you as a message.", a.id)}
}

func (e *Engine) drive(ctx context.Context, a *agentRun, text, callID string) (string, error) {
	a.turn.Lock()
	defer a.turn.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.mu.Lock()
	if a.stopped {
		a.active, a.cancel, a.inbox = false, nil, nil
		a.mu.Unlock()
		return "", errors.New("stopped")
	}
	a.active, a.cancel = true, cancel
	a.mu.Unlock()
	e.jobs.Set(a.id, tool.Running, "")
	start := len(a.child.PathEntries())
	if _, err := a.child.AppendMessage(model.UserText(text)); err != nil {
		a.mu.Lock()
		a.active, a.cancel, a.inbox = false, nil, nil
		a.mu.Unlock()
		e.jobs.Set(a.id, tool.Failed, err.Error())
		return "", err
	}
	call := &client.Call{ID: callID, Name: a.def.Name}
	e.emit(client.Event{Kind: client.AgentStart, Agent: a.def.Name, Title: a.title, Text: text, Child: a.child.ID, Call: call})
	r := &runner{e: e, sess: a.child, env: a.env, tools: a.tools, offered: a.offered, system: a.system, context: a.context, route: a.route, getModel: func() *model.Model { return a.model }, effort: a.def.Effort, agent: a.def.Name, task: a.task, steer: a.take}
	end, err := r.loop(ctx)
	a.mu.Lock()
	a.active, a.cancel, a.inbox = false, nil, nil
	stopped := a.stopped
	a.mu.Unlock()
	e.jobs.StopOwned(a.id)
	answer := ""
	entries := a.child.PathEntries()
	if start < len(entries) {
		entries = entries[start:]
	} else {
		entries = nil
	}
	for _, en := range entries {
		if msg, ok := session.DecodeMessage(en); ok && msg.Role == model.Assistant && msg.Text() != "" {
			answer = msg.Text()
		}
	}
	e.emit(client.Event{Kind: client.AgentEnd, Agent: a.def.Name, Title: a.title, Text: answer, Child: a.child.ID, End: end, Err: err, Call: call})
	switch {
	case stopped:
		err = errors.New("stopped")
	case err != nil:
	case end == client.EndCancelled:
		err = errors.New("cancelled")
	case end == client.EndBlocked:
		err = errors.New("the guard blocked too many of its calls")
	case answer == "":
		err = errors.New("the subagent ended without an answer")
	}
	state := tool.Done
	detail := ""
	if answer != "" {
		detail = "answer: " + truncate(firstLine(answer), 200)
	}
	if err != nil {
		state = tool.Failed
		if detail == "" {
			detail = err.Error()
		}
	}
	e.jobs.Set(a.id, state, detail)
	return answer, err
}
