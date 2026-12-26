package turn

import (
	"context"

	"github.com/michelangelogubinelli/waffle/internal/agent"
	"github.com/michelangelogubinelli/waffle/internal/config"
	"github.com/michelangelogubinelli/waffle/internal/guard"
	"github.com/michelangelogubinelli/waffle/internal/hook"
	"github.com/michelangelogubinelli/waffle/internal/knowledge"
	"github.com/michelangelogubinelli/waffle/internal/mcp"
	"github.com/michelangelogubinelli/waffle/internal/model"
	"github.com/michelangelogubinelli/waffle/internal/session"
	"github.com/michelangelogubinelli/waffle/internal/tool"
)

type Setup struct {
	Config   config.Config
	Repo     knowledge.Repo
	Cwd      string
	Session  *session.Session
	Tier     string
	Headless bool
	MCP      bool
}

func Open(ctx context.Context, s Setup) (*Engine, error) {
	cfg := s.Config
	reg := model.NewRegistry(cfg)
	know := knowledge.Load(config.Expand(cfg.Skills), s.Repo, config.DataDir())
	agents := agent.Load(config.Expand(cfg.Skills), s.Repo.Root, cfg.Tiers)
	var eng *Engine
	judge := &guard.Judge{
		Model: cfg.Guard.Judge, Fallback: cfg.Guard.Fallback, Decider: reg.Decider, Resolve: reg.Resolve,
		Environment: cfg.Guard.Environment, Block: cfg.Guard.Block, AllowRules: cfg.Guard.AllowRules,
		OnUsage: func(u guard.Usage) {
			if eng != nil {
				eng.AddJudgeUsage(u)
			}
		},
	}
	g := guard.New(cfg.Guard, s.Repo.Name, judge)
	hooks, hookWarnings := hook.New(cfg.Hooks)
	var hub *mcp.Hub
	if s.MCP && len(cfg.MCP) > 0 {
		hub = mcp.Start(cfg.MCP, s.Cwd)
	}
	eng, err := New(ctx, Options{
		Config: cfg, Registry: reg, Knowledge: know, Agents: agents, Guard: g, Hooks: hooks, MCP: hub,
		Session: s.Session, Cwd: s.Cwd, Tier: s.Tier, Headless: s.Headless,
	})
	if err != nil {
		if hub != nil {
			hub.Close()
		}
		return nil, err
	}
	var w []string
	for _, list := range [][]string{cfg.Warnings, know.Warnings, agents.Warnings, g.Warnings, hookWarnings, reg.Warn, eng.warnings} {
		w = append(w, list...)
	}
	eng.warnings = w
	return eng, nil
}

func (e *Engine) CheckCommand(ctx context.Context, command, ask string) guard.Decision {
	if ask == "" {
		ask = "(no message)"
	}
	gc := e.guardContext(e.env, nil)
	gc.UserMessages = []string{ask}
	return e.opt.Guard.Check(ctx, guard.Auto, guard.Call{Tool: "bash", Effect: tool.Exec, Args: mustArgs(map[string]any{"command": command})}, gc)
}
