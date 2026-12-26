package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/michelangelogubinelli/waffle/internal/agent"
	"github.com/michelangelogubinelli/waffle/internal/client"
	"github.com/michelangelogubinelli/waffle/internal/config"
	"github.com/michelangelogubinelli/waffle/internal/model"
	"github.com/michelangelogubinelli/waffle/internal/session"
	"github.com/michelangelogubinelli/waffle/internal/tool"
)

func (e *Engine) agentDone(name, answer string, err error) {
	if e.bg.Err() != nil {
		return
	}
	text := fmt.Sprintf("<waffle>The %s agent finished. Its answer, for you to check and relay:\n\n%s</waffle>", name, answer)
	if err != nil {
		text = fmt.Sprintf("<waffle>The %s agent stopped: %v\n\n%s</waffle>", name, err, answer)
	}
	e.deliver(text)
}

func (e *Engine) Agents() []agent.Definition { return e.opt.Agents.List() }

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
	if e.opt.Headless {
		answer, err := e.runAgent(ctx, def, in.Description, in.Task, callID)
		if err != nil {
			return tool.Errorf("%s: %v", def.Name, err)
		}
		return tool.Result{Content: tool.Clip(answer)}
	}
	e.agents.Add(1)
	go func() {
		defer e.agents.Done()
		answer, err := e.runAgent(e.bg, def, in.Description, in.Task, callID)
		e.agentDone(def.Name, answer, err)
	}()
	return tool.Result{Content: fmt.Sprintf("Started the %s agent in the background; the user can see it working. Its answer will come to you as a message when it finishes. Go on with anything that does not depend on it, or end your turn with one short line at most.", def.Name)}
}

func (e *Engine) runAgent(ctx context.Context, def agent.Definition, title, task, callID string) (string, error) {
	m, err := e.opt.Registry.Resolve(ctx, def.ModelName())
	if err != nil {
		return "", err
	}
	parent := e.opt.Session
	child, err := session.Create(config.DataDir(), session.Meta{Cwd: e.env.Cwd(), Repo: e.opt.Knowledge.Repo.Name, Agent: def.Name, Parent: parent.ID, Tier: def.ModelName()})
	if err != nil {
		return "", err
	}
	defer child.Close()
	_, _ = parent.Append(session.Marker, session.MarkerData{Type: session.MarkAgent, Text: def.Name, Child: child.ID})
	e.emit(client.Event{Kind: client.AgentStart, Agent: def.Name, Title: title, Text: task, Child: child.ID, Call: &client.Call{ID: callID, Name: def.Name}})
	e.loadExternal(ctx)
	tools := e.toolSet().Without("agent", "memory")
	if len(def.Tools) > 0 {
		tools = tools.Only(def.Tools)
	}
	if len(def.Disallowed) > 0 {
		tools = tools.Without(def.Disallowed...)
	}
	system := def.Prompt(e.opt.Knowledge, e.env.Cwd(), e.scratch)
	if def.Context == "fork" {
		system = agent.ForkPrompt(e.prompt)
		for _, msg := range e.opt.Session.Messages() {
			if msg.Role == model.Assistant && slices.ContainsFunc(msg.Blocks, func(b model.Block) bool { return b.CallID == callID }) {
				var keep []model.Block
				for _, b := range msg.Blocks {
					if b.Type != model.ToolCall {
						keep = append(keep, b)
					}
				}
				msg.Blocks = keep
				if len(keep) == 0 {
					continue
				}
			}
			_, _ = child.AppendMessage(msg)
		}
	}
	_, _ = child.AppendMessage(model.UserText(task))
	env := e.newEnv(child)
	env.Snapshot = e.opt.Session.SaveSnapshot
	env.SetCwd(e.env.Cwd())
	env.OnBgDone = nil
	env.Agent = nil
	r := &runner{e: e, sess: child, env: env, tools: tools, system: system, getModel: func() *model.Model { return m }, effort: def.Effort, agent: def.Name, task: task}
	end, err := r.loop(ctx)
	answer := ""
	for _, en := range child.PathEntries() {
		if msg, ok := session.DecodeMessage(en); ok && msg.Role == model.Assistant && msg.Text() != "" {
			answer = msg.Text()
		}
	}
	e.emit(client.Event{Kind: client.AgentEnd, Agent: def.Name, Title: title, Text: answer, Child: child.ID, End: end, Err: err, Call: &client.Call{ID: callID, Name: def.Name}})
	if err != nil {
		return answer, err
	}
	if end == client.EndCancelled {
		return answer, errors.New("cancelled")
	}
	if answer == "" {
		return "", errors.New("the subagent ended without an answer")
	}
	return answer, nil
}
