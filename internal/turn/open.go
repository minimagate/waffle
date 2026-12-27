package turn

import (
	"context"
	"fmt"

	"github.com/minimagate/waffle/internal/agent"
	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/guard"
	"github.com/minimagate/waffle/internal/hook"
	"github.com/minimagate/waffle/internal/knowledge"
	"github.com/minimagate/waffle/internal/live"
	"github.com/minimagate/waffle/internal/mcp"
	"github.com/minimagate/waffle/internal/memory"
	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/session"
	"github.com/minimagate/waffle/internal/tool"
)

type Setup struct {
	Config   config.Config
	Repo     knowledge.Repo
	Cwd      string
	Session  *session.Session
	Tier     string
	Headless bool
	MCP      bool
	Live     bool
	Reflect  func(session string)
}

func Open(ctx context.Context, s Setup) (*Engine, error) {
	cfg := s.Config
	reg := model.NewRegistry(cfg)
	know := knowledge.Load(config.Dir(), s.Repo)
	agents := agent.Load(config.Dir(), s.Repo.Checkout(), cfg.Models)
	var eng *Engine
	judge := &guard.Judge{
		Model: cfg.Guard.Judge, API: cfg.Guard.JudgeAPI, Fallback: cfg.Guard.Fallback, Decider: reg.Decider, Resolve: reg.Resolve,
		Slug:        func(name string) string { s, _, _ := reg.Slug(name); return s },
		Environment: cfg.Guard.Environment, Block: cfg.Guard.Block, AllowRules: cfg.Guard.AllowRules,
		OnUsage: func(u guard.Usage) {
			if eng != nil {
				eng.addJudgeUsage(u)
			}
		},
	}
	g := guard.New(cfg.Guard, s.Repo.TrustName(), judge)
	hooks, hookWarnings := hook.Load(config.HooksPath())
	cwd := resumeWorktree(s.Repo, s.Session, s.Cwd)
	var entry *live.Entry
	var liveWarnings []string
	if s.Live {
		var err error
		if entry, err = joinLive(s.Repo, s.Session, cwd); err != nil {
			entry = nil
			liveWarnings = append(liveWarnings, fmt.Sprintf("sessions: %v; other sessions will not see this one", err))
		}
		go pruneWorktrees(s.Repo)
	}
	var trees *tool.Worktrees
	if main := s.Repo.MainCheckout(); main != "" {
		trees = &tool.Worktrees{Main: main, Copy: cfg.Worktree.Copy}
	}
	var hub *mcp.Hub
	if s.MCP && len(cfg.MCP) > 0 {
		hub = mcp.Start(cfg.MCP, s.Cwd, func(name string, c config.MCP) bool { return g.Trusted(MCPTrustKey(s.Repo, name, c)) })
	}
	eng, err := newEngine(ctx, deps{
		Config: cfg, Registry: reg, Knowledge: know, Memory: memory.New(config.Dir(), s.Repo.Name), Agents: agents, Guard: g, Hooks: hooks, MCP: hub,
		Session: s.Session, Live: entry, Worktrees: trees, Cwd: cwd, Tier: s.Tier, Headless: s.Headless, Reflect: s.Reflect,
	})
	if err != nil {
		if hub != nil {
			hub.Close()
		}
		if entry != nil {
			entry.Leave()
		}
		return nil, err
	}
	var w []string
	var mcpWarnings []string
	if hub != nil {
		mcpWarnings = hub.Warnings()
	}
	for _, list := range [][]string{cfg.Warnings, know.Warnings, agents.Warnings, g.Warnings, hookWarnings, mcpWarnings, reg.Warnings(), liveWarnings, eng.warnings} {
		w = append(w, list...)
	}
	eng.warnings = w
	return eng, nil
}
