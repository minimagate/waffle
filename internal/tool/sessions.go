package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/minimagate/waffle/internal/live"
	"github.com/minimagate/waffle/internal/worktree"
)

type Worktrees struct {
	Main string
	Copy []string
}

type SessionsTool struct{}

func (SessionsTool) Name() string   { return "sessions" }
func (SessionsTool) Effect() Effect { return Read }
func (SessionsTool) Description() string {
	return "See the other Waffle sessions working in this repository right now: where each works, on which branch, what it is doing and the files it edited. Also lists your checkout's uncommitted changes with who made them, and the repository's worktrees. Call it before your first edit."
}
func (SessionsTool) Schema() json.RawMessage { return schema(``) }

func (SessionsTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	if env.Live == nil {
		return Result{Content: "Sessions are not tracked here, so there is no one to coordinate with."}
	}
	main := ""
	if env.Worktrees != nil {
		main = env.Worktrees.Main
	}
	label := func(root, branch string) string {
		where := root
		switch {
		case main != "" && root == main:
			where = "the main checkout " + root
		case main != "" && worktree.Name(main, root) != "":
			where = fmt.Sprintf("worktree %s (%s)", worktree.Name(main, root), root)
		}
		if branch != "" {
			where += " on " + branch
		}
		return where
	}
	var sb strings.Builder
	cur, git := worktree.Locate(env.Cwd())
	if git {
		fmt.Fprintf(&sb, "You work in %s.\n", label(cur.Root, cur.Branch))
	} else {
		fmt.Fprintf(&sb, "You work in %s, outside git.\n", env.Cwd())
	}
	others := env.Live.Others()
	if len(others) == 0 {
		sb.WriteString("No other live session here.\n")
	} else {
		sb.WriteString("Other live sessions:\n")
		for _, r := range others {
			name := r.ID
			if r.Title != "" {
				name = fmt.Sprintf("%q (%s)", r.Title, r.ID)
			}
			state := r.State
			if r.Doing != "" && r.State == live.Working {
				state += ": " + r.Doing
			}
			fmt.Fprintf(&sb, "- %s, %s, in %s, updated %s ago.", name, state, label(r.Checkout, r.Branch), ago(r.Updated))
			if len(r.Edited) > 0 {
				sb.WriteString(" Edited: " + listFiles(r.Checkout, r.Edited, 12) + ".")
			}
			sb.WriteString("\n")
		}
	}
	if git {
		if dirty, err := worktree.Dirty(cur.Root); err == nil && len(dirty) > 0 {
			mine := env.Live.Record().Edited
			sb.WriteString("Uncommitted changes in your checkout:\n")
			for i, f := range dirty {
				if i == 30 {
					fmt.Fprintf(&sb, "- and %d more\n", len(dirty)-i)
					break
				}
				who := "no live session made it"
				if slices.Contains(mine, f) {
					who = "by you"
				}
				for _, r := range others {
					if slices.Contains(r.Edited, f) {
						who = "by " + r.ID
					}
				}
				fmt.Fprintf(&sb, "- %s (%s)\n", rel(cur.Root, f), who)
			}
		} else if err == nil {
			sb.WriteString("Your checkout has no uncommitted changes.\n")
		}
	}
	if main != "" {
		if trees := worktree.List(main); len(trees) > 0 {
			sb.WriteString("Worktrees:\n")
			for _, t := range trees {
				user := "free"
				if git && t.Path == cur.Root {
					user = "yours"
				}
				for _, r := range others {
					if r.Checkout == t.Path {
						user = "in use by " + r.ID
					}
				}
				fmt.Fprintf(&sb, "- %s on %s (%s)\n", worktree.Name(main, t.Path), t.Branch, user)
			}
		}
	}
	return Result{Content: strings.TrimRight(sb.String(), "\n")}
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
}

func rel(root, path string) string {
	if r, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return path
}

func listFiles(root string, files []string, limit int) string {
	var names []string
	for i, f := range files {
		if i == limit {
			names = append(names, fmt.Sprintf("and %d more", len(files)-i))
			break
		}
		names = append(names, rel(root, f))
	}
	return strings.Join(names, ", ")
}

type WorktreeTool struct{}

func (WorktreeTool) Name() string   { return "worktree" }
func (WorktreeTool) Effect() Effect { return Write }
func (WorktreeTool) Description() string {
	return "Work in a worktree of this repository, kept in .waffle/worktrees/. enter creates one on a new branch from the freshly fetched default branch (or opens an existing one) and moves you into it: relative paths and shell commands then start there. exit moves you back to the main checkout; remove also deletes the worktree, which must have no uncommitted changes, and its branch if merged."
}
func (WorktreeTool) Schema() json.RawMessage {
	return schema(`"action":{"type":"string","enum":["enter","exit"]},"name":{"type":"string","description":"enter: the worktree and its branch, short and specific, such as fix-login-redirect"},"remove":{"type":"boolean","description":"exit: also delete the worktree"}`, "action")
}

func (WorktreeTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Action string `json:"action"`
		Name   string `json:"name"`
		Remove bool   `json:"remove"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	if env.Worktrees == nil || env.Worktrees.Main == "" {
		return Errorf("worktrees need a git repository")
	}
	main := env.Worktrees.Main
	cur, _ := worktree.Locate(env.Cwd())
	switch in.Action {
	case "enter":
		name := strings.TrimSpace(in.Name)
		if name == "" {
			return Errorf("enter needs a name")
		}
		path := worktree.Path(main, name)
		if cur.Root == path {
			return Result{Content: "You are already in " + path + "."}
		}
		if env.Live != nil {
			for _, r := range env.Live.Others() {
				if r.Checkout == path {
					return Errorf("session %s works in %s: pick another name", r.ID, path)
				}
			}
			_ = env.Live.Update(func(r *live.Record) { r.Checkout, r.Branch = path, "" })
		}
		made, err := worktree.Create(main, name, env.Worktrees.Copy)
		if err != nil {
			if env.Live != nil {
				_ = env.Live.Update(func(r *live.Record) { r.Checkout, r.Branch = cur.Root, cur.Branch })
			}
			if made.New {
				return Errorf("created %s, but %v", made.Path, err)
			}
			return Errorf("%v", err)
		}
		env.SetCwd(made.Path)
		var sb strings.Builder
		switch {
		case !made.New:
			fmt.Fprintf(&sb, "Entered the existing worktree %s, on branch %s.", made.Path, made.Branch)
		case made.Base != "":
			fmt.Fprintf(&sb, "Created worktree %s on the new branch %s from %s, and entered it.", made.Path, made.Branch, made.Base)
		default:
			fmt.Fprintf(&sb, "Created worktree %s on the existing branch %s, and entered it.", made.Path, made.Branch)
		}
		sb.WriteString(" Your working directory is now the worktree: work and run commands there, never in " + main + ".")
		if len(made.Copied) > 0 {
			sb.WriteString(" Copied from the main checkout: " + strings.Join(made.Copied, ", ") + ".")
		}
		if made.New {
			sb.WriteString(" If the project needs setup to build or test, such as installing dependencies, run it here first.")
		}
		return Result{Content: sb.String()}
	case "exit":
		if worktree.Name(main, cur.Root) == "" {
			return Errorf("you are not in one of this repository's worktrees")
		}
		env.SetCwd(main)
		if !in.Remove {
			return Result{Content: fmt.Sprintf("Back in the main checkout %s. The worktree %s stays, with its branch %s.", main, cur.Root, cur.Branch)}
		}
		kept, err := worktree.Remove(main, cur.Root)
		if err != nil {
			env.SetCwd(cur.Root)
			return Errorf("%v; you are still in the worktree", err)
		}
		msg := fmt.Sprintf("Removed the worktree %s and moved back to the main checkout %s.", cur.Root, main)
		if kept {
			msg += fmt.Sprintf(" Its branch %s is not merged, so it stays.", cur.Branch)
		}
		return Result{Content: msg}
	}
	return Errorf("action is enter or exit")
}
