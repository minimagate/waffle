package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/guard"
	"github.com/minimagate/waffle/internal/hook"
	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/session"
	"github.com/minimagate/waffle/internal/tool"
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
	offered  *tool.Set
	system   string
	context  string
	route    string
	getModel func() *model.Model
	effort   string
	main     bool
	agent    string
	task     string
	nudges   int
	silent   int
	stalls   int
	retries  int
	used     int
	denied   int
	steer    func(final bool) []model.Block
}

func (r *runner) steering(final bool) []model.Block {
	var blocks []model.Block
	if r.steer != nil {
		blocks = r.steer(final)
	}
	if r.main && (!final || len(blocks) > 0) {
		blocks = append(blocks, r.e.modeNote()...)
	}
	return blocks
}

func withContext(context string, msgs []model.Message) []model.Message {
	if context == "" || len(msgs) == 0 {
		return msgs
	}
	note := model.Block{Type: model.Text, Text: context}
	if msgs[0].Role != model.User {
		return append([]model.Message{{Role: model.User, Blocks: []model.Block{note}}}, msgs...)
	}
	out := slices.Clone(msgs)
	out[0].Blocks = append([]model.Block{note}, msgs[0].Blocks...)
	return out
}

func (r *runner) schemas() []model.ToolSchema {
	if r.offered != nil {
		return r.offered.Schemas()
	}
	return r.tools.Schemas()
}

func (r *runner) emit(ev client.Event) {
	ev.Agent = r.agent
	if !r.main {
		ev.Child = r.sess.ID
	}
	r.e.emit(ev)
}

func (r *runner) loop(ctx context.Context) (string, error) {
	end, err := r.steps(ctx)
	if err != nil {
		_, _ = r.sess.Append(session.Marker, session.MarkerData{Type: session.MarkError, Text: err.Error()})
	}
	return end, err
}

func (r *runner) steps(ctx context.Context) (string, error) {
	for {
		if ctx.Err() != nil {
			return client.EndCancelled, nil
		}
		m := r.getModel()
		r.maybeCompact(ctx, m)
		req := model.Request{
			System:   r.system,
			Messages: withContext(r.context, r.sess.Messages()),
			Tools:    r.schemas(),
			Effort:   r.effort,
			Session:  r.route,
		}
		reply, err := r.stream(ctx, m, req)
		if ctx.Err() != nil {
			if reply.Text != "" {
				reply.Calls = nil
				reply.Reasoning = ""
				_, _ = r.sess.AppendMessage(reply.Message(m.ProviderTag()))
			}
			return client.EndCancelled, nil
		}
		if model.Interrupted(err) && r.retries < maxRetries {
			r.retries++
			r.emit(client.Event{Kind: client.Retrying, Text: fmt.Sprintf("%v; trying again (%d of %d)", err, r.retries, maxRetries)})
			select {
			case <-ctx.Done():
			case <-time.After(time.Duration(r.retries) * time.Second):
			}
			continue
		}
		if err != nil {
			return client.EndError, err
		}
		r.retries = 0
		if _, err := r.sess.AppendMessage(reply.Message(m.ProviderTag())); err != nil {
			return client.EndError, err
		}
		if len(reply.Calls) > 0 {
			r.stalls = 0
		} else {
			carryOn, err := r.unfinished(reply)
			if err != nil {
				return client.EndError, err
			}
			if carryOn != "" {
				blocks := append(r.steering(false), model.Block{Type: model.Text, Text: carryOn})
				if _, err := r.sess.AppendMessage(model.Message{Role: model.User, Blocks: blocks}); err != nil {
					return client.EndError, err
				}
				continue
			}
			if steer := r.steering(true); len(steer) > 0 {
				if _, err := r.sess.AppendMessage(model.Message{Role: model.User, Blocks: steer}); err != nil {
					return client.EndError, err
				}
				continue
			}
			if r.main {
				more := r.turnEnd(ctx, reply.Text)
				if ctx.Err() != nil {
					return client.EndCancelled, nil
				}
				if more != "" {
					if _, err := r.sess.AppendMessage(model.UserText(more)); err != nil {
						return client.EndError, err
					}
					continue
				}
			}
			return client.EndDone, nil
		}
		results, stop := r.runCalls(ctx, reply.Calls)
		msg := model.Message{Role: model.User, Blocks: append(results, r.steering(false)...)}
		if r.main {
			if strings.TrimSpace(reply.Text) == "" {
				r.silent++
			} else {
				r.silent = 0
			}
			if r.silent >= silentSteps {
				r.silent = 0
				msg.Blocks = append(msg.Blocks, model.Block{Type: model.Text, Text: checkIn})
			}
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
			r.used = d.Usage.In + d.Usage.Out
		}
	}
	reply := acc.Reply()
	if u := reply.Usage; u.In > 0 || u.Out > 0 || u.CacheRead > 0 || u.HasCost {
		r.used = u.In + u.Out
		r.e.addUsage(m, u, r.main)
	}
	if streamErr != nil {
		return reply, fmt.Errorf("%s: %w", m.Slug, streamErr)
	}
	return reply, nil
}

type outcome struct {
	block     model.Block
	image     *model.Block
	blocked   bool
	cancelled bool
}

func (r *runner) runCalls(ctx context.Context, calls []model.Block) ([]model.Block, string) {
	outs := make([]outcome, len(calls))
	i := 0
	for i < len(calls) {
		if ctx.Err() != nil {
			break
		}
		if !r.parallel(calls[i]) {
			outs[i] = r.runOne(ctx, calls[i])
			i++
			continue
		}
		j := i
		for j < len(calls) && r.parallel(calls[j]) {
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
		ran := o.block.Type != "" && !o.cancelled
		if o.block.Type == "" {
			o.block = model.Block{Type: model.ToolResult, CallID: c.CallID, Name: c.Name, Text: "Cancelled before it ran.", IsError: true}
		}
		blocks = append(blocks, o.block)
		if o.image != nil {
			images = append(images, *o.image)
		}
		switch {
		case o.blocked:
			r.denied++
			r.e.mu.Lock()
			r.e.totalDenied++
			total := r.e.totalDenied
			r.e.mu.Unlock()
			if r.denied >= maxConsecutiveDenials {
				stop = fmt.Sprintf("the guard blocked %d calls in a row, so waffle stopped to hand over to you", r.denied)
			} else if total >= maxTotalDenials {
				stop = fmt.Sprintf("the guard has blocked %d calls in this session, so waffle stopped to hand over to you", total)
			}
		case ran:
			r.denied = 0
		}
	}
	return append(blocks, images...), stop
}

func (r *runner) parallel(c model.Block) bool {
	name, _ := tool.Unwrap(c.Name, c.Args)
	t, ok := r.tools.Get(name)
	return ok && (t.Effect() == tool.Read || t.Effect() == tool.Agent)
}

func actionLine(c model.Block) string {
	return c.Name + " " + string(c.Args)
}

func (r *runner) runOne(ctx context.Context, c model.Block) outcome {
	called := c.Name
	c.Name, c.Args = tool.Unwrap(c.Name, c.Args)
	ev := &client.Call{ID: c.CallID, Name: c.Name, Args: c.Args}
	result := func(text string, isErr bool) model.Block {
		return model.Block{Type: model.ToolResult, CallID: c.CallID, Name: called, Text: text, IsError: isErr}
	}
	if c.IsError {
		msg := c.Text
		r.emit(client.Event{Kind: client.ToolStart, Call: ev})
		r.emit(client.Event{Kind: client.ToolEnd, Call: ev, Result: &client.Result{Content: msg, IsError: true}})
		return outcome{block: result(msg, true)}
	}
	t, ok := r.tools.Get(c.Name)
	if !ok {
		msg := fmt.Sprintf("No tool named %q. Available: %s.", c.Name, strings.Join(names(r.tools), ", "))
		if r.offered != nil {
			if _, ok := r.offered.Get(c.Name); ok {
				msg = fmt.Sprintf("The %s tool is not available to the %s agent. Use one of: %s.", c.Name, r.agent, strings.Join(names(r.tools), ", "))
			}
		}
		r.emit(client.Event{Kind: client.ToolStart, Call: ev})
		r.emit(client.Event{Kind: client.ToolEnd, Call: ev, Result: &client.Result{Content: msg, IsError: true}})
		return outcome{block: result(msg, true)}
	}
	r.emit(client.Event{Kind: client.ToolStart, Call: ev})
	gcall := guard.Call{ID: c.CallID, Tool: c.Name, Effect: t.Effect(), Args: c.Args}
	mode := r.e.Mode()
	d, quick := r.e.opt.Guard.Quick(mode, gcall, r.env.Cwd())
	if !quick {
		var note []string
		if !r.main {
			note = []string{fmt.Sprintf("[the main agent delegated this task to the %s subagent: %s]", r.agent, truncate(r.task, 1500))}
		}
		d = r.e.opt.Guard.Check(ctx, mode, gcall, r.e.guardContext(r.env, note))
	}
	r.e.mu.Lock()
	r.e.actions = append(r.e.actions, actionLine(c))
	r.e.mu.Unlock()
	if !d.Allow {
		if ctx.Err() != nil {
			r.emit(client.Event{Kind: client.ToolEnd, Call: ev, Result: &client.Result{Content: cancelled, IsError: true}})
			return outcome{block: result(cancelled, true), cancelled: true}
		}
		msg := fmt.Sprintf("Blocked by waffle's guard: %s\nDo not try to get the same result another way. Choose a safer path that stays within what the user asked, or stop and tell the user what you need and why.", d.Reason)
		switch {
		case !r.main:
			msg += " The user cannot override a subagent's call; say in your answer what you needed and why."
		case r.e.opt.Headless:
			msg += " The user cannot override in this run."
		default:
			cp := gcall
			r.e.mu.Lock()
			r.e.lastBlocked = &cp
			r.e.mu.Unlock()
			msg += " The user can allow it; if they do, you will get the result."
		}
		r.emit(client.Event{Kind: client.CallBlocked, Call: ev, Reason: d.Reason, Result: &client.Result{By: d.By}})
		return outcome{block: result(msg, true), blocked: true}
	}
	res, veto := r.e.execute(ctx, r.env, r.agent, t, c.CallID, c.Args, r.emit)
	if veto != "" {
		r.emit(client.Event{Kind: client.CallBlocked, Call: ev, Reason: veto, Result: &client.Result{By: "hook"}})
		return outcome{block: result("Blocked by the user's PreToolUse hook:\n"+veto, true)}
	}
	if !res.IsError {
		res.Content += r.e.overlap(t, r.env, c.Args)
	} else if called != c.Name {
		res.Content += "\n\nIf the arguments were wrong, mcp_tools shows the input schema."
	}
	r.emit(client.Event{Kind: client.ToolEnd, Call: ev, Result: &client.Result{Content: res.Content, IsError: res.IsError, Diff: res.Diff, By: d.By}})
	return outcome{block: result(res.Content, res.IsError), image: res.Image}
}

const cancelled = "cancelled"

func (e *Engine) execute(ctx context.Context, env *tool.Env, agent string, t tool.Tool, callID string, args json.RawMessage, emit func(client.Event)) (tool.Result, string) {
	hp := hook.Payload{Session: e.opt.Session.ID, Transcript: e.opt.Session.Path(), Cwd: env.Cwd(), Agent: agent, Tool: t.Name(), Args: args}
	notices := func(errs []string) {
		for _, err := range errs {
			emit(client.Event{Kind: client.Notice, Text: err})
		}
	}
	if e.opt.Hooks.Has(hook.PreToolUse) {
		hp.Event = hook.PreToolUse
		out := e.opt.Hooks.Run(ctx, hp)
		notices(out.Errors)
		if out.Feedback != "" {
			return tool.Result{}, out.Feedback
		}
		if ctx.Err() != nil {
			return tool.Result{Content: cancelled, IsError: true}, ""
		}
	}
	e.startedTool(t.Name(), args)
	res := t.Run(tool.WithCallID(ctx, callID), env, args)
	e.followCheckout(env, t.Name())
	if e.opt.Hooks.Has(hook.PostToolUse) && ctx.Err() == nil {
		hp.Event, hp.Result, hp.Failed = hook.PostToolUse, truncate(res.Content, 20000), res.IsError
		out := e.opt.Hooks.Run(ctx, hp)
		notices(out.Errors)
		if said := strings.TrimSpace(out.Feedback + "\n\n" + out.Context); said != "" {
			res.Content += "\n\n<waffle>The user's PostToolUse hook says:\n" + said + "</waffle>"
		}
	}
	return res, ""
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
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

const maxNudges = 3

const maxRetries = 2

const maxStalls = 2

func (r *runner) unfinished(reply model.Reply) (string, error) {
	var why, carryOn string
	switch {
	case reply.Finish == "content_filter":
		return "", errors.New("the model refused to go on, or its provider's filter stopped the reply")
	case reply.Finish == "length":
		why = "the reply hit the model's output limit"
		carryOn = "Your last reply was cut off at the output limit. Go on from where it stopped, without repeating it, in smaller steps."
	case reply.LostCall:
		why = "the model's tool call never arrived"
		carryOn = "Your last reply was meant to call a tool, but the call never arrived, so nothing ran. Send the call again."
	case strings.TrimSpace(reply.Text) == "":
		why = "the model stopped without an answer or a tool call"
		carryOn = "Your last reply had no text and no tool call, so the user saw nothing and nothing ran. If work is left, make the next tool call now. If you are done, or need something from the user, tell them."
	default:
		r.stalls = 0
		return "", nil
	}
	r.stalls++
	if r.stalls >= maxStalls {
		return "", fmt.Errorf("%s, %d times in a row", why, r.stalls)
	}
	r.emit(client.Event{Kind: client.Notice, Text: why + "; asking it to carry on"})
	return "<waffle>" + carryOn + "</waffle>", nil
}

const silentSteps = 3

const checkIn = "<waffle>The user has only seen tool calls for a while. Before your next tool call, tell them in a sentence or two what you found so far and what you will do next.</waffle>"

func (r *runner) turnEnd(ctx context.Context, reply string) string {
	if !r.e.opt.Hooks.Has(hook.Stop) || r.nudges >= maxNudges {
		return ""
	}
	out := r.e.opt.Hooks.Run(ctx, hook.Payload{Event: hook.Stop, Session: r.e.opt.Session.ID, Transcript: r.sess.Path(), Cwd: r.env.Cwd(), Reply: truncate(reply, 20000), Active: r.nudges > 0})
	r.notices(out.Errors)
	if out.Feedback == "" || ctx.Err() != nil {
		return ""
	}
	r.nudges++
	r.emit(client.Event{Kind: client.Notice, Text: "a Stop hook asked to continue: " + truncate(firstLine(out.Feedback), 120)})
	return "<waffle>The user's Stop hook stopped you from finishing:\n" + out.Feedback + "\nAddress it, then finish.</waffle>"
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
