package turn

import (
	"context"
	"errors"
	"fmt"

	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/guard"
	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/session"
	"github.com/minimagate/waffle/internal/tool"
	"github.com/minimagate/waffle/internal/worktree"
)

func (e *Engine) userMessages() []string {
	var out []string
	for _, en := range e.opt.Session.PathEntries() {
		m, ok := session.DecodeMessage(en)
		if !ok || m.Role != model.User {
			continue
		}
		if said := m.Said(); said != "" {
			out = append(out, said)
		}
	}
	return out
}

func (e *Engine) guardContext(env *tool.Env, extra []string) guard.Context {
	repo := e.opt.Knowledge.Repo
	e.mu.Lock()
	acts := append(append([]string(nil), e.actions...), extra...)
	e.mu.Unlock()
	root, branch := repo.Root, repo.Branch
	if repo.Git {
		if c, ok := worktree.Locate(env.Cwd()); ok {
			branch = c.Branch
			if c.Main == repo.Main {
				root = c.Root
			}
		}
	}
	return guard.Context{
		UserMessages: e.userMessages(),
		Actions:      acts,
		Cwd:          env.Cwd(),
		Root:         root,
		Git:          repo.Git,
		Remote:       repo.Remote,
		Branch:       branch,
		Session:      e.opt.Session.ID,
		Scratch:      e.scratch,
	}
}

func (e *Engine) LastBlocked() (guard.Call, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.lastBlocked == nil {
		return guard.Call{}, false
	}
	return *e.lastBlocked, true
}

func (e *Engine) Override(always bool) error {
	e.mu.Lock()
	if e.isClosed {
		e.mu.Unlock()
		return errors.New("engine is closing")
	}
	if e.lastBlocked == nil {
		e.mu.Unlock()
		return errors.New("no blocked call to allow")
	}
	call := *e.lastBlocked
	e.mu.Unlock()
	t, ok := e.toolSet().Get(call.Tool)
	if !ok {
		return fmt.Errorf("unknown tool %s", call.Tool)
	}
	if always {
		if err := e.opt.Guard.AddTrust(call, e.env.Cwd()); err != nil {
			return err
		}
	}
	e.mu.Lock()
	if e.isClosed {
		e.mu.Unlock()
		return errors.New("engine is closing")
	}
	e.lastBlocked = nil
	ctx, cancel := context.WithCancel(e.bg)
	e.nextOverride++
	oid := e.nextOverride
	e.overrides[oid] = cancel
	e.agents.Add(1)
	e.mu.Unlock()
	go func() {
		defer e.agents.Done()
		defer func() {
			cancel()
			e.mu.Lock()
			delete(e.overrides, oid)
			e.mu.Unlock()
		}()
		ev := &client.Call{ID: call.ID + "-override", Name: call.Tool, Args: call.Args}
		e.emit(client.Event{Kind: client.ToolStart, Call: ev})
		by, how := "you", "once"
		if always {
			by, how = "you, always", "always for this repository"
		}
		res, veto := e.execute(ctx, e.env, "", t, ev.ID, call.Args, e.emit)
		if veto != "" {
			e.emit(client.Event{Kind: client.CallBlocked, Call: ev, Reason: veto, Result: &client.Result{By: "hook"}})
			if e.bg.Err() != nil {
				return
			}
			e.deliver(fmt.Sprintf("<waffle>The user overrode the guard and allowed your blocked %s call (%s), but the user's PreToolUse hook blocked it:\n%s</waffle>", call.Tool, how, veto))
			return
		}
		e.emit(client.Event{Kind: client.ToolEnd, Call: ev, Result: &client.Result{Content: res.Content, IsError: res.IsError, Diff: res.Diff, By: by}})
		if e.bg.Err() != nil {
			return
		}
		e.deliver(fmt.Sprintf("<waffle>The user overrode the guard and allowed your blocked %s call (%s). It has now run. Result:\n%s</waffle>", call.Tool, how, tool.Clip(res.Content)))
	}()
	return nil
}

func (e *Engine) TrustPath() string { return e.opt.Guard.TrustPath() }

func (e *Engine) CheckCommand(ctx context.Context, command, ask string) guard.Decision {
	if ask == "" {
		ask = "(no message)"
	}
	gc := e.guardContext(e.env, nil)
	gc.UserMessages = []string{ask}
	return e.opt.Guard.Check(ctx, guard.Auto, guard.Call{Tool: "bash", Effect: tool.Exec, Args: mustArgs(map[string]any{"command": command})}, gc)
}
