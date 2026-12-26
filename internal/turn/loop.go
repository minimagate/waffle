package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/michelangelogubinelli/waffle/internal/agent"
	"github.com/michelangelogubinelli/waffle/internal/client"
	"github.com/michelangelogubinelli/waffle/internal/config"
	"github.com/michelangelogubinelli/waffle/internal/guard"
	"github.com/michelangelogubinelli/waffle/internal/hook"
	"github.com/michelangelogubinelli/waffle/internal/model"
	"github.com/michelangelogubinelli/waffle/internal/session"
	"github.com/michelangelogubinelli/waffle/internal/tool"
)

func mustArgs(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

type runner struct {
	e        *Engine
	sess     *session.Session
	env      *tool.Env
	tools    *tool.Set
	system   string
	getModel func() *model.Model
	effort   string
	main     bool
	agent    string
	task     string
	nudges   int
}

func stripOldReasoning(msgs []model.Message) []model.Message {
	start := -1
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role != model.User {
			continue
		}
		results := false
		for _, b := range msgs[i].Blocks {
			if b.Type == model.ToolResult {
				results = true
			}
		}
		if !results {
			start = i
			break
		}
	}
	out := make([]model.Message, len(msgs))
	for i, m := range msgs {
		if i < start && m.Role == model.Assistant {
			var keep []model.Block
			for _, b := range m.Blocks {
				if b.Type != model.Reasoning {
					keep = append(keep, b)
				}
			}
			m.Blocks = keep
		}
		out[i] = m
	}
	return out
}

func (r *runner) emit(ev client.Event) {
	ev.Agent = r.agent
	if !r.main {
		ev.Child = r.sess.ID
	}
	r.e.emit(ev)
}

func (r *runner) loop(ctx context.Context) (string, error) {
	for step := 0; ; step++ {
		if ctx.Err() != nil {
			return client.EndCancelled, nil
		}
		m := r.getModel()
		if r.main {
			if err := r.e.maybeCompact(ctx, m); err != nil && ctx.Err() == nil {
				r.emit(client.Event{Kind: client.Notice, Text: "compaction failed: " + err.Error()})
			}
		}
		req := model.Request{
			System:   r.system,
			Messages: stripOldReasoning(r.sess.Messages()),
			Tools:    r.tools.Schemas(),
			Effort:   r.effort,
			Session:  r.sess.ID,
		}
		if r.main && r.e.Mode() == guard.Plan {
			req.Messages = append(req.Messages, model.UserText("<waffle>Plan mode is on: investigate with read-only tools and propose a plan. Edits and commands that change anything are blocked until the user switches to auto.</waffle>"))
		}
		reply, err := r.stream(ctx, m, req)
		if ctx.Err() != nil {
			if reply.Text != "" || reply.Reasoning != "" {
				reply.Calls = nil
				_, _ = r.sess.AppendMessage(reply.Message(m.ProviderTag()))
			}
			return client.EndCancelled, nil
		}
		if err != nil {
			return client.EndError, err
		}
		if _, err := r.sess.AppendMessage(reply.Message(m.ProviderTag())); err != nil {
			return client.EndError, err
		}
		if len(reply.Calls) == 0 {
			if reply.Finish == "length" {
				r.emit(client.Event{Kind: client.Notice, Text: "the reply hit the model's output limit"})
			}
			if r.main {
				if steer := r.e.takeSteering(); len(steer) > 0 {
					_, _ = r.sess.AppendMessage(model.Message{Role: model.User, Blocks: steer})
					continue
				}
				if more := r.turnEnd(ctx, reply.Text); more != "" {
					_, _ = r.sess.AppendMessage(model.UserText(more))
					continue
				}
			}
			return client.EndDone, nil
		}
		results, stop := r.runCalls(ctx, reply.Calls)
		msg := model.Message{Role: model.User, Blocks: results}
		if r.main {
			msg.Blocks = append(msg.Blocks, r.e.takeSteering()...)
		}
		if _, err := r.sess.AppendMessage(msg); err != nil {
			return client.EndError, err
		}
		if ctx.Err() != nil {
			return client.EndCancelled, nil
		}
		if stop != "" {
			r.emit(client.Event{Kind: client.Notice, Text: stop})
			return client.EndBlocked, nil
		}
	}
}

func (r *runner) stream(ctx context.Context, m *model.Model, req model.Request) (model.Reply, error) {
	ch, err := m.Stream(ctx, req)
	if err != nil {
		return model.Reply{}, fmt.Errorf("%s: %w", m.Slug, err)
	}
	var acc model.Accumulator
	var streamErr error
	for d := range ch {
		if d.Err != nil {
			streamErr = d.Err
			continue
		}
		acc.Add(d)
		switch {
		case d.Text != "":
			r.emit(client.Event{Kind: client.TextDelta, Text: d.Text})
		case d.Reasoning != "":
			r.emit(client.Event{Kind: client.ReasoningDelta, Text: d.Reasoning})
		case d.Usage != nil:
			r.e.addUsage(m, *d.Usage, r.main)
		}
	}
	reply := acc.Reply()
	if streamErr != nil {
		return reply, fmt.Errorf("%s: %w", m.Slug, streamErr)
	}
	return reply, nil
}

type outcome struct {
	block   model.Block
	image   *model.Block
	blocked bool
	judged  bool
}

func (r *runner) runCalls(ctx context.Context, calls []model.Block) ([]model.Block, string) {
	outs := make([]outcome, len(calls))
	i := 0
	for i < len(calls) {
		if ctx.Err() != nil {
			break
		}
		t, ok := r.tools.Get(calls[i].Name)
		parallel := ok && (t.Effect() == tool.Read || t.Effect() == tool.Agent)
		if !parallel {
			outs[i] = r.runOne(ctx, calls[i])
			i++
			continue
		}
		j := i
		for j < len(calls) {
			tj, ok := r.tools.Get(calls[j].Name)
			if !ok || (tj.Effect() != tool.Read && tj.Effect() != tool.Agent) {
				break
			}
			j++
		}
		var wg sync.WaitGroup
		for k := i; k < j; k++ {
			wg.Add(1)
			go func(k int) {
				defer wg.Done()
				outs[k] = r.runOne(ctx, calls[k])
			}(k)
		}
		wg.Wait()
		i = j
	}
	var blocks []model.Block
	var images []model.Block
	stop := ""
	for k, c := range calls {
		o := outs[k]
		if o.block.Type == "" {
			o.block = model.Block{Type: model.ToolResult, CallID: c.CallID, Name: c.Name, Text: "Cancelled before it ran.", IsError: true}
		}
		blocks = append(blocks, o.block)
		if o.image != nil {
			images = append(images, *o.image)
		}
		if o.blocked && o.block.Text != "cancelled" {
			r.e.mu.Lock()
			r.e.consecutive++
			r.e.totalDenied++
			cons, total := r.e.consecutive, r.e.totalDenied
			r.e.mu.Unlock()
			if cons >= MaxConsecutiveDenials {
				stop = fmt.Sprintf("the guard blocked %d calls in a row, so waffle stopped to hand over to you", cons)
			} else if total >= MaxTotalDenials {
				stop = fmt.Sprintf("the guard has blocked %d calls in this session, so waffle stopped to hand over to you", total)
			}
		} else if o.block.Type == model.ToolResult && !o.blocked {
			r.e.mu.Lock()
			r.e.consecutive = 0
			r.e.mu.Unlock()
		}
	}
	return append(blocks, images...), stop
}

func actionLine(c model.Block) string {
	return c.Name + " " + string(c.Args)
}

func (r *runner) runOne(ctx context.Context, c model.Block) outcome {
	ev := &client.Call{ID: c.CallID, Name: c.Name, Args: c.Args}
	result := func(text string, isErr bool) model.Block {
		return model.Block{Type: model.ToolResult, CallID: c.CallID, Name: c.Name, Text: text, IsError: isErr}
	}
	if c.IsError {
		msg := "The arguments were not valid JSON and could not be repaired: " + truncate(c.Text, 500) + "\nSend the call again with valid JSON."
		r.emit(client.Event{Kind: client.ToolStart, Call: ev})
		r.emit(client.Event{Kind: client.ToolEnd, Call: ev, Result: &client.Result{Content: msg, IsError: true}})
		return outcome{block: result(msg, true)}
	}
	t, ok := r.tools.Get(c.Name)
	if !ok {
		msg := fmt.Sprintf("No tool named %q. Available: %s.", c.Name, strings.Join(names(r.tools), ", "))
		r.emit(client.Event{Kind: client.ToolStart, Call: ev})
		r.emit(client.Event{Kind: client.ToolEnd, Call: ev, Result: &client.Result{Content: msg, IsError: true}})
		return outcome{block: result(msg, true)}
	}
	r.emit(client.Event{Kind: client.ToolStart, Call: ev})
	gcall := guard.Call{ID: c.CallID, Tool: c.Name, Effect: t.Effect(), Args: c.Args}
	var extra []string
	if !r.main {
		extra = []string{fmt.Sprintf("[the main agent delegated this task to the %s subagent: %s]", r.agent, truncate(r.task, 1500))}
	}
	mode := r.e.Mode()
	d := r.e.opt.Guard.Check(ctx, mode, gcall, r.e.guardContext(r.env, extra))
	r.e.mu.Lock()
	r.e.actions = append(r.e.actions, actionLine(c))
	r.e.mu.Unlock()
	if !d.Allow {
		if ctx.Err() != nil {
			return outcome{block: result("cancelled", true)}
		}
		r.e.mu.Lock()
		r.e.blocked[c.CallID] = gcall
		r.e.lastBlocked = c.CallID
		r.e.mu.Unlock()
		r.emit(client.Event{Kind: client.CallBlocked, Call: ev, Reason: d.Reason, Result: &client.Result{By: d.By}})
		msg := fmt.Sprintf("Blocked by waffle's guard: %s\nDo not try to get the same result another way. Choose a safer path that stays within what the user asked, or stop and tell the user what you need and why.", d.Reason)
		if r.e.opt.Headless {
			msg += " The user cannot override in this run."
		} else {
			msg += " The user can allow it; if they do, you will get the result."
		}
		return outcome{block: result(msg, true), blocked: true}
	}
	hp := hook.Payload{Session: r.e.opt.Session.ID, Cwd: r.env.Cwd(), Agent: r.agent, Tool: c.Name, Args: c.Args}
	if r.e.opt.Hooks.Has(hook.BeforeTool) {
		hp.Event = hook.BeforeTool
		out := r.e.opt.Hooks.Run(ctx, hp)
		r.notices(out.Errors)
		if out.Feedback != "" {
			r.emit(client.Event{Kind: client.CallBlocked, Call: ev, Reason: out.Feedback, Result: &client.Result{By: "hook"}})
			return outcome{block: result("Blocked by the user's before_tool hook:\n"+out.Feedback, true)}
		}
	}
	res := t.Run(tool.WithCallID(ctx, c.CallID), r.env, c.Args)
	if r.e.opt.Hooks.Has(hook.AfterTool) {
		hp.Event, hp.Result, hp.Failed = hook.AfterTool, truncate(res.Content, 20000), res.IsError
		out := r.e.opt.Hooks.Run(ctx, hp)
		r.notices(out.Errors)
		if out.Feedback != "" {
			res.Content += "\n\n<waffle>The user's after_tool hook says:\n" + out.Feedback + "</waffle>"
		}
	}
	r.emit(client.Event{Kind: client.ToolEnd, Call: ev, Result: &client.Result{Content: res.Content, IsError: res.IsError, Diff: res.Diff, By: d.By}})
	o := outcome{block: result(res.Content, res.IsError), judged: strings.HasPrefix(d.By, "judge")}
	if res.Image != nil {
		o.image = res.Image
	}
	return o
}

func names(s *tool.Set) []string {
	var out []string
	for _, t := range s.List() {
		out = append(out, t.Name())
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

const maxNudges = 3

func (r *runner) turnEnd(ctx context.Context, reply string) string {
	if !r.e.opt.Hooks.Has(hook.TurnEnd) || r.nudges >= maxNudges {
		return ""
	}
	out := r.e.opt.Hooks.Run(ctx, hook.Payload{Event: hook.TurnEnd, Session: r.e.opt.Session.ID, Cwd: r.env.Cwd(), Reply: truncate(reply, 20000)})
	r.notices(out.Errors)
	if out.Feedback == "" || ctx.Err() != nil {
		return ""
	}
	r.nudges++
	r.emit(client.Event{Kind: client.Notice, Text: "a turn_end hook asked to continue: " + truncate(firstLine(out.Feedback), 120)})
	return "<waffle>The user's turn_end hook stopped you from finishing:\n" + out.Feedback + "\nAddress it, then finish.</waffle>"
}

func (r *runner) notices(errs []string) {
	for _, e := range errs {
		r.emit(client.Event{Kind: client.Notice, Text: e})
	}
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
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
			avail = append(avail, d.Name)
		}
		return tool.Errorf("no agent named %q; available: %s", in.Name, strings.Join(avail, ", "))
	}
	if e.opt.Headless {
		answer, err := e.RunAgent(ctx, def, in.Description, in.Task, callID)
		if err != nil {
			return tool.Errorf("%s: %v", def.Name, err)
		}
		return tool.Result{Content: tool.Clip(answer)}
	}
	e.agents.Add(1)
	go func() {
		defer e.agents.Done()
		answer, err := e.RunAgent(e.bg, def, in.Description, in.Task, callID)
		e.agentDone(def.Name, answer, err)
	}()
	return tool.Result{Content: fmt.Sprintf("Started %s in the background; the user can see it working. Its answer will come to you as a message when it finishes. Go on with anything that does not depend on it, or end your turn with one short line at most.", agent.DisplayName(def.Name))}
}

func (e *Engine) RunAgent(ctx context.Context, def agent.Definition, title, task, callID string) (string, error) {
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
	_, _ = parent.Append(session.Marker, session.MarkerData{Type: "agent", Text: def.Name, Child: child.ID})
	e.emit(client.Event{Kind: client.AgentStart, Agent: def.Name, Title: title, Text: task, Child: child.ID, Call: &client.Call{ID: callID, Name: def.Name}})
	e.loadExternal(ctx)
	tools := e.toolSet().Without("agent")
	if len(def.Tools) > 0 {
		tools = tools.Only(def.Tools)
	}
	if len(def.Disallowed) > 0 {
		tools = tools.Without(def.Disallowed...)
	}
	system := def.Prompt(e.opt.Knowledge, e.scratch)
	if def.Context == "fork" {
		system = e.prompt
		for _, msg := range e.opt.Session.Messages() {
			if msg.Role == model.Assistant {
				var keep []model.Block
				for _, b := range msg.Blocks {
					if b.Type != model.ToolCall || b.CallID != callID {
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
