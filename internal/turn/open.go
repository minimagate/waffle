package turn

import (
	"context"
	"path/filepath"

	"github.com/minimagate/waffle/internal/agent"
	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/guard"
	"github.com/minimagate/waffle/internal/hook"
	"github.com/minimagate/waffle/internal/knowledge"
	"github.com/minimagate/waffle/internal/mcp"
	"github.com/minimagate/waffle/internal/memory"
	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/session"
)

type Setup struct {
	Config   config.Config
	Repo     knowledge.Repo
	Cwd      string
	Session  *session.Session
	Tier     string
	Headless bool
	MCP      bool
	Reflect  func(session string)
}

func Open(ctx context.Context, s Setup) (*Engine, error) {
	cfg := s.Config
	reg := model.NewRegistry(cfg)
	root := config.Expand(cfg.Agents)
	know := knowledge.Load(root, s.Repo)
	agents := agent.Load(root, s.Repo.Root, cfg.Tiers)
	var eng *Engine
	judge := &guard.Judge{
		Model: cfg.Guard.Judge, Fallback: cfg.Guard.Fallback, Decider: reg.Decider, Resolve: reg.Resolve,
		Environment: cfg.Guard.Environment, Block: cfg.Guard.Block, AllowRules: cfg.Guard.AllowRules,
		OnUsage: func(u guard.Usage) {
			if eng != nil {
				eng.addJudgeUsage(u)
			}
		},
	}
	g := guard.New(cfg.Guard, s.Repo.Name, judge, filepath.Join(root, hook.File))
	hooks, hookWarnings := hook.Load(root)
	var hub *mcp.Hub
	if s.MCP && len(cfg.MCP) > 0 {
		hub = mcp.Start(cfg.MCP, s.Cwd)
	}
	eng, err := newEngine(ctx, deps{
		Config: cfg, Registry: reg, Knowledge: know, Memory: memory.New(config.DataDir(), s.Repo.Name), Agents: agents, Guard: g, Hooks: hooks, MCP: hub,
		Session: s.Session, Cwd: s.Cwd, Tier: s.Tier, Headless: s.Headless, Reflect: s.Reflect,
	})
	if err != nil {
		if hub != nil {
			hub.Close()
		}
		return nil, err
	}
	var w []string
	var mcpWarnings []string
	if hub != nil {
		mcpWarnings = hub.Warnings()
	}
	for _, list := range [][]string{cfg.Warnings, know.Warnings, agents.Warnings, g.Warnings, hookWarnings, mcpWarnings, reg.Warnings(), eng.warnings} {
		w = append(w, list...)
	}
	eng.warnings = w
	return eng, nil
}
