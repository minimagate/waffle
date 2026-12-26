package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/michelangelogubinelli/waffle/internal/agent"
	"github.com/michelangelogubinelli/waffle/internal/client"
	"github.com/michelangelogubinelli/waffle/internal/config"
	"github.com/michelangelogubinelli/waffle/internal/guard"
	"github.com/michelangelogubinelli/waffle/internal/hook"
	"github.com/michelangelogubinelli/waffle/internal/knowledge"
	"github.com/michelangelogubinelli/waffle/internal/mcp"
	"github.com/michelangelogubinelli/waffle/internal/model"
	"github.com/michelangelogubinelli/waffle/internal/session"
	"github.com/michelangelogubinelli/waffle/internal/tui"
	"github.com/michelangelogubinelli/waffle/internal/turn"
)

func main() {
	os.Exit(run())
}

func run() int {
	var (
		prompt     = flag.String("p", "", "run one turn headless and print the answer")
		resume     = flag.String("r", "", "resume a session by id, or \"last\"")
		cont       = flag.Bool("c", false, "continue the latest session in this directory")
		tier       = flag.String("model", "", "tier or provider/model slug for the main agent")
		plan       = flag.Bool("plan", false, "start in plan mode")
		verbose    = flag.Bool("v", false, "headless: print tool calls to stderr")
		version    = flag.Bool("version", false, "print the version")
		showPrompt = flag.Bool("print-prompt", false, "print the main agent's system prompt and exit")
		check      = flag.String("guard", "", "judge one bash command with the guard, as if I had asked for it in -p, and exit")
		prefill    = flag.String("prefill", "", "start the TUI with this text in the prompt")
	)
	flag.Parse()
	if *version {
		fmt.Println("waffle", model.Version)
		return 0
	}
	if *prompt == "" && flag.NArg() > 0 {
		*prompt = strings.Join(flag.Args(), " ")
	}
	if *prompt == "-" {
		b, _ := io.ReadAll(os.Stdin)
		*prompt = string(b)
	}
	cwd, _ := os.Getwd()
	repo := knowledge.DetectRepo(cwd)
	cfg, err := config.Load(repo.Root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 2
	}
	ctx := context.Background()
	reg := model.NewRegistry(cfg)
	know := knowledge.Load(config.Expand(cfg.Skills), repo, config.DataDir())
	agents := agent.Load(config.Expand(cfg.Skills), repo.Root, cfg.Tiers)

	var warnings []string
	warnings = append(warnings, cfg.Warnings...)
	warnings = append(warnings, know.Warnings...)
	warnings = append(warnings, agents.Warnings...)

	var sess *session.Session
	switch {
	case *resume != "":
		sess, err = session.Open(config.DataDir(), *resume)
	case *cont:
		var id string
		id, err = session.Latest(config.DataDir(), cwd)
		if err == nil {
			sess, err = session.Open(config.DataDir(), id)
		}
	default:
		t := *tier
		if t == "" {
			t = config.DefaultTier
		}
		sess, err = session.Create(config.DataDir(), session.Meta{Cwd: cwd, Repo: repo.Name, Agent: "waffle", Tier: t})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 2
	}
	defer sess.Close()

	startTier := *tier
	if startTier == "" {
		startTier = lastTier(sess)
	}

	var eng *turn.Engine
	judge := &guard.Judge{
		Primary:     cfg.Guard.Judge,
		Fallback:    cfg.Guard.Fallback,
		Resolve:     reg.Resolve,
		Environment: cfg.Guard.Environment,
		Block:       cfg.Guard.Block,
		AllowRules:  cfg.Guard.AllowRules,
		OnUsage: func(u guard.Usage) {
			if eng != nil {
				eng.AddJudgeUsage(u)
			}
		},
	}
	g := guard.New(cfg.Guard, repo.Name, judge)
	warnings = append(warnings, g.Warnings...)
	hooks, hookWarnings := hook.New(cfg.Hooks)
	warnings = append(warnings, hookWarnings...)
	var hub *mcp.Hub
	if !*showPrompt && *check == "" && len(cfg.MCP) > 0 {
		hub = mcp.Start(cfg.MCP, cwd)
	}

	eng, err = turn.New(ctx, turn.Options{
		Config: cfg, Registry: reg, Knowledge: know, Agents: agents, Guard: g, Hooks: hooks, MCP: hub,
		Session: sess, Cwd: cwd, Tier: startTier, Headless: *prompt != "" || *check != "",
	})
	if err != nil {
		if hub != nil {
			hub.Close()
		}
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 2
	}
	defer eng.Close()
	warnings = append(warnings, reg.Warn...)
	warnings = append(warnings, eng.Warnings()...)
	if *plan {
		eng.SetMode(guard.Plan)
	}

	if *showPrompt {
		fmt.Println(eng.Prompt())
		return 0
	}
	if *check != "" {
		ask := *prompt
		if ask == "" {
			ask = "(no message)"
		}
		d := g.Check(ctx, guard.Auto, guard.Call{Tool: "bash", Effect: "exec", Args: []byte(fmt.Sprintf(`{"command":%q}`, *check))}, guard.Context{
			UserMessages: []string{ask}, Cwd: cwd, Root: repo.Root, Repo: repo.Name, Remote: repo.Remote, Branch: repo.Branch, Session: sess.ID,
		})
		verdict := "allow"
		if !d.Allow {
			verdict = "block"
		}
		fmt.Printf("%s  by %s  %s\n", verdict, d.By, d.Reason)
		if !d.Allow {
			return 3
		}
		return 0
	}
	if *prompt != "" {
		for _, w := range warnings {
			fmt.Fprintln(os.Stderr, "waffle: warning:", w)
		}
		text, _ := eng.Expand(*prompt)
		in := client.Parse(text, cwd)
		if in.Kind == client.Command && in.Command == "/waffle" {
			var made []string
			in, made, err = eng.Setup()
			if err != nil {
				fmt.Fprintln(os.Stderr, "waffle:", err)
				return 1
			}
			if len(made) > 0 {
				fmt.Fprintln(os.Stderr, "waffle: created "+strings.Join(made, ", "))
			}
		}
		if in.Kind != client.Message {
			fmt.Fprintln(os.Stderr, "waffle: -p takes a message, not a command")
			return 2
		}
		code := client.Headless(eng, in, os.Stdout, os.Stderr, *verbose)
		if *verbose {
			u := eng.Usage()
			fmt.Fprintf(os.Stderr, "· session %s · ↑%d ↓%d · $%.4f\n", sess.ID, u.In, u.Out, u.Cost)
		}
		return code
	}
	code, next := tui.Run(eng, tui.Options{Warnings: warnings, Version: model.Version, Cwd: cwd, Resumed: *resume != "" || *cont, DataDir: filepath.Clean(config.DataDir()), Prefill: *prefill, Thinking: cfg.UI.ThinkingLines()})
	if next == nil {
		return code
	}
	eng.Close()
	sess.Close()
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 1
	}
	args := []string{"waffle"}
	if *tier != "" {
		args = append(args, "-model", *tier)
	}
	if err := syscall.Exec(self, append(args, next...), os.Environ()); err != nil {
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 1
	}
	return 0
}

func lastTier(s *session.Session) string {
	t := s.Meta.Tier
	for _, e := range s.All() {
		if e.Kind != session.Marker {
			continue
		}
		var md session.MarkerData
		if json.Unmarshal(e.Data, &md) == nil && md.Type == "model" {
			t = md.Text
		}
	}
	if t == "" {
		t = config.DefaultTier
	}
	return t
}
