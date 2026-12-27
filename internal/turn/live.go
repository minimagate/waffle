package turn

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/knowledge"
	"github.com/minimagate/waffle/internal/live"
	"github.com/minimagate/waffle/internal/session"
	"github.com/minimagate/waffle/internal/tool"
	"github.com/minimagate/waffle/internal/worktree"
)

func liveDir(repo knowledge.Repo) string {
	if main := repo.MainCheckout(); main != "" {
		return filepath.Join(config.RepoDir(main), "active")
	}
	return filepath.Join(config.Dir(), "active")
}

func resumeWorktree(repo knowledge.Repo, s *session.Session, cwd string) string {
	main := repo.MainCheckout()
	path := s.LastMarker(session.MarkWorktree, "")
	if main == "" || path == "" || worktree.Name(main, path) == "" {
		return cwd
	}
	if c, ok := worktree.Locate(path); ok && c.Root == path && c.Main == main {
		return path
	}
	return cwd
}

func joinLive(repo knowledge.Repo, s *session.Session, cwd string) (*live.Entry, error) {
	rec := live.Record{ID: s.ID, Title: s.LastMarker(session.MarkTitle, ""), Checkout: cwd}
	if c, ok := worktree.Locate(cwd); ok {
		rec.Checkout, rec.Branch = c.Root, c.Branch
	}
	if main := repo.MainCheckout(); main != "" {
		if err := worktree.Exclude(main); err != nil {
			return nil, err
		}
	}
	return live.Join(liveDir(repo), rec)
}

func pruneWorktrees(repo knowledge.Repo) {
	main := repo.MainCheckout()
	if main == "" {
		return
	}
	dir := liveDir(repo)
	worktree.Prune(main, func(root string) bool {
		return slices.ContainsFunc(live.List(dir), func(r live.Record) bool { return r.Checkout == root })
	}, time.Hour)
}

func (e *Engine) setLive(change func(*live.Record)) {
	if e.opt.Live != nil {
		_ = e.opt.Live.Update(change)
	}
}

func (e *Engine) snapshot(path string) error {
	if e.opt.Live != nil {
		e.opt.Live.Edit(realFile(path))
	}
	return e.opt.Session.SaveSnapshot(path)
}

func realFile(path string) string {
	if dir, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		return filepath.Join(dir, filepath.Base(path))
	}
	return path
}

func (e *Engine) startedTool(name string, args json.RawMessage) {
	e.setLive(func(r *live.Record) {
		r.Doing = truncate(strings.TrimSpace(name+" "+client.Summary(name, args)), 120)
	})
}

func (e *Engine) followCheckout(env *tool.Env, name string) {
	if env != e.env || (name != "bash" && name != "worktree") {
		return
	}
	cwd := env.Cwd()
	root, branch := cwd, ""
	c, ok := worktree.Locate(cwd)
	if ok {
		root, branch = c.Root, c.Branch
	}
	e.setLive(func(r *live.Record) { r.Checkout, r.Branch = root, branch })
	tree := ""
	if main := e.opt.Knowledge.Repo.MainCheckout(); ok && main != "" && c.Main == main && worktree.Name(main, root) != "" {
		tree = root
	}
	e.mu.Lock()
	changed := tree != e.worktree
	e.worktree = tree
	e.mu.Unlock()
	if changed {
		_, _ = e.opt.Session.Append(session.Marker, session.MarkerData{Type: session.MarkWorktree, Text: tree})
	}
}

func (e *Engine) overlap(t tool.Tool, env *tool.Env, args json.RawMessage) string {
	if e.opt.Live == nil || !e.opt.Config.Sessions.On() || t.Effect() != tool.Write || t.Name() == "worktree" {
		return ""
	}
	var in struct {
		Path string `json:"path"`
	}
	if json.Unmarshal(args, &in) != nil || in.Path == "" {
		return ""
	}
	path := realFile(env.Abs(in.Path))
	var who []string
	for _, r := range e.opt.Live.Others() {
		if slices.Contains(r.Edited, path) {
			name := r.ID
			if r.Title != "" {
				name = fmt.Sprintf("%q (%s)", r.Title, r.ID)
			}
			who = append(who, name)
		}
	}
	if len(who) == 0 {
		return ""
	}
	return fmt.Sprintf("\n\n<waffle>Session %s, still running, edited this file too. Check with sessions where it works before you go on, and tell the user if your changes may collide.</waffle>", strings.Join(who, " and "))
}

func (e *Engine) sessionsBrief(ctx context.Context) string {
	if e.opt.Live == nil || !e.opt.Config.Sessions.On() || e.opt.Knowledge.Repo.MainCheckout() == "" {
		return ""
	}
	return tool.SessionsTool{}.Run(ctx, e.env, nil).Content
}
