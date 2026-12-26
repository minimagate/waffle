package turn

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/michelangelogubinelli/waffle/internal/client"
	"github.com/michelangelogubinelli/waffle/internal/guard"
	"github.com/michelangelogubinelli/waffle/internal/model"
	"github.com/michelangelogubinelli/waffle/internal/session"
	"github.com/michelangelogubinelli/waffle/internal/tool"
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
	branch := repo.Branch
	if repo.Git {
		if b, err := exec.Command("git", "-C", env.Cwd(), "branch", "--show-current").Output(); err == nil {
			branch = strings.TrimSpace(string(b))
		}
	}
	return guard.Context{
		UserMessages: e.userMessages(),
		Actions:      acts,
		Cwd:          env.Cwd(),
		Root:         repo.Root,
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
	c, ok := e.blocked[e.lastBlocked]
	return c, ok
}

func (e *Engine) Override(always bool) error {
	e.mu.Lock()
	call, ok := e.blocked[e.lastBlocked]
	if ok {
		delete(e.blocked, e.lastBlocked)
		e.lastBlocked = ""
	}
	e.mu.Unlock()
	if !ok {
		return errors.New("no blocked call to allow")
	}
	if always {
		if err := e.opt.Guard.AddTrust(call, e.env.Cwd()); err != nil {
			return err
		}
	}
	t, ok := e.toolSet().Get(call.Tool)
	if !ok {
		return fmt.Errorf("unknown tool %s", call.Tool)
	}
	e.agents.Add(1)
	go func() {
		defer e.agents.Done()
		ev := &client.Call{ID: call.ID + "-override", Name: call.Tool, Args: call.Args}
		e.emit(client.Event{Kind: client.ToolStart, Call: ev})
		by, how := "you", "once"
		if always {
			by, how = "you, always", "always for this repository"
		}
		res, veto := e.execute(e.bg, e.env, "", t, ev.ID, call.Args, e.emit)
		if veto != "" {
			res = tool.Result{Content: "Blocked by the user's before_tool hook:\n" + veto, IsError: true}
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
