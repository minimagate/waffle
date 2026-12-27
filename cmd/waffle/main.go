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
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/guard"
	"github.com/minimagate/waffle/internal/knowledge"
	"github.com/minimagate/waffle/internal/memory"
	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/session"
	"github.com/minimagate/waffle/internal/tui"
	"github.com/minimagate/waffle/internal/turn"
)

func main() {
	os.Exit(run())
}

func run() int {
	if code, err := subcommand(os.Args[1:]); err == nil {
		return code
	}
	var (
		prompt     = flag.String("p", "", "run one turn headless and print the answer")
		resume     = flag.String("r", "", "resume a session by id, or \"last\"; alone, pick one")
		cont       = flag.Bool("c", false, "continue the latest session in this directory")
		tier       = flag.String("model", "", "model alias or provider/model for the main agent")
		plan       = flag.Bool("plan", false, "start in plan mode")
		verbose    = flag.Bool("v", false, "headless: print tool calls to stderr")
		jsonOut    = flag.Bool("json", false, "headless: print every event as a JSON line, then a result line")
		setup      = flag.String("setup", "", "set up and exit: \"defaults\" writes ~/.waffle/settings.toml if it is missing, \"rex\" teaches Rex to show, resume and brief Waffle")
		version    = flag.Bool("version", false, "print the version")
		upgrade    = flag.Bool("update", false, "replace this binary with the newest release and exit")
		showPrompt = flag.Bool("print-prompt", false, "print the main agent's system prompt and exit")
		check      = flag.String("guard", "", "judge one bash command with the guard, as if I had asked for it in -p, and exit")
		prefill    = flag.String("prefill", "", "start the TUI with this text in the prompt")
		reflect    = flag.String("reflect", "", "update memory from a finished session; waffle runs this by itself")
	)
	flagArgs, pick := bareResume(os.Args[1:])
	_ = flag.CommandLine.Parse(flagArgs)
	resumeToken := tui.TakeResumeToken()
	if *version {
		fmt.Println("waffle", model.Version)
		return 0
	}
	if *upgrade {
		return update()
	}
	if *reflect != "" {
		return reflectSessions(*reflect)
	}
	if *setup != "" {
		return setUp(*setup)
	}
	if err := ensureHome(); err != nil {
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 2
	}
	if *prompt == "" && flag.NArg() > 0 {
		*prompt = strings.Join(flag.Args(), " ")
	}
	headless := *prompt != ""
	if *prompt == "-" {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintln(os.Stderr, "waffle:", err)
			return 2
		}
		*prompt = string(b)
	}
	if headless && strings.TrimSpace(*prompt) == "" {
		fmt.Fprintln(os.Stderr, "waffle: the prompt is empty")
		return 2
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 2
	}
	repo := knowledge.DetectRepo(cwd)
	cfg, err := config.Load(repo.Checkout())
	if err != nil {
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 2
	}
	if _, _, err := model.NewRegistry(cfg).Slug(config.MainModel); err != nil && *tier == "" && !headless && *resume == "" && !*cont && *check == "" && !*showPrompt && term.IsTerminal(os.Stdin.Fd()) {
		say("Welcome to Waffle. It needs a model first: log in to a provider.")
		if code := login(nil); code != 0 {
			return code
		}
		if cfg, err = config.Load(repo.Checkout()); err != nil {
			fmt.Fprintln(os.Stderr, "waffle:", err)
			return 2
		}
	}
	ctx := context.Background()
	var sess *session.Session
	switch {
	case *resume != "":
		sess, err = session.Open(config.Dir(), *resume)
	case *cont:
		var id string
		if id, err = session.Latest(config.Dir(), cwd); err != nil || id == "" {
			fmt.Fprintln(os.Stderr, "waffle: no earlier session in this directory to continue")
			return 2
		}
		sess, err = session.Open(config.Dir(), id)
	default:
		t := *tier
		if t == "" {
			t = config.MainModel
		}
		if _, _, err := model.NewRegistry(cfg).Slug(t); err != nil {
			fmt.Fprintln(os.Stderr, "waffle:", err)
			return 2
		}
		sess, err = session.Create(config.Dir(), session.Meta{Cwd: cwd, Repo: repo.Name, Agent: "waffle", Tier: t})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 2
	}
	defer sess.Close()

	startTier := *tier
	if startTier == "" {
		startTier = config.LegacyAlias(sess.LastMarker(session.MarkModel, sess.Meta.Tier))
		if _, _, err := model.NewRegistry(cfg).Slug(startTier); err != nil && startTier != "" {
			fmt.Fprintf(os.Stderr, "waffle: warning: the session's model %q is not set up here (%v); using main\n", startTier, err)
			startTier = ""
		}
	}
	if startTier == "" {
		startTier = config.MainModel
	}
	eng, err := turn.Open(ctx, turn.Setup{
		Config: cfg, Repo: repo, Cwd: cwd, Session: sess, Tier: startTier,
		Headless: *prompt != "" || *check != "", MCP: !*showPrompt && *check == "", Live: !*showPrompt && *check == "",
		Reflect: func(id string) {
			if cfg.Memory.On() {
				_ = memory.Spawn(id)
			}
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 2
	}
	defer eng.Close()
	warnings := eng.Warnings()
	if *plan || guard.Mode(sess.LastMarker(session.MarkMode, "")) == guard.Plan {
		eng.SetMode(guard.Plan)
	}

	if *showPrompt {
		fmt.Println(eng.Prompt())
		return 0
	}
	if *check != "" {
		d := eng.CheckCommand(ctx, *check, *prompt)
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
		in := client.Parse(*prompt, cwd)
		if text, custom := eng.Expand(*prompt); custom {
			in = client.Expanded(*prompt, text, cwd)
		}
		if in.Kind == client.Command && in.Command == "/init" {
			var made []string
			if in, made, err = eng.SetUpRepo(); err != nil {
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
		if *jsonOut {
			code, text := client.Stream(eng, in, os.Stdout)
			u := eng.Usage()
			_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
				"type": "result", "exit": code, "text": text, "session": sess.ID,
				"usage": map[string]any{"in": u.In, "out": u.Out, "cost": u.Cost},
			})
			eng.Close()
			remember(cfg, eng.Memory(), sess)
			return code
		}
		code := client.Headless(eng, in, os.Stdout, os.Stderr, *verbose)
		if *verbose {
			u := eng.Usage()
			fmt.Fprintf(os.Stderr, "· session %s · ↑%d ↓%d · $%.4f\n", sess.ID, u.In, u.Out, u.Cost)
		}
		eng.Close()
		remember(cfg, eng.Memory(), sess)
		return code
	}
	code, next := tui.Run(eng, tui.Options{Warnings: warnings, Version: model.Version, Cwd: cwd, Resumed: *resume != "" || *cont, Home: filepath.Clean(config.Dir()), Prefill: *prefill, Thinking: cfg.UI.ThinkingLines(), Recap: cfg.UI.RecapAfter(), Resume: resumeToken, Pick: pick})
	eng.Close()
	remember(cfg, eng.Memory(), sess)
	if next == nil {
		return code
	}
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
	if err := syscall.Exec(self, append(args, next...), tui.ResumeEnv(resumeToken)); err != nil {
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 1
	}
	return 0
}

func remember(cfg config.Config, mem *memory.Memory, s *session.Session) {
	if !cfg.Memory.On() {
		return
	}
	for _, msg := range s.Messages() {
		if msg.Role == model.User && msg.Said() != "" {
			if !mem.Reflected(s.ID, s.Leaf()) {
				_ = memory.Spawn(s.ID)
			}
			return
		}
	}
}

func reflectSessions(id string) int {
	cfg, err := config.Load("")
	if err != nil {
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	first, err := session.Load(config.Dir(), id)
	if err != nil {
		return 2
	}
	meta := first.Meta
	mem := memory.New(config.Dir(), meta.Repo)
	logf := func(format string, a ...any) {
		_ = os.MkdirAll(mem.Dir(), 0o755)
		if f, err := os.OpenFile(filepath.Join(mem.Dir(), "reflect.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			fmt.Fprintf(f, "%s "+format+"\n", append([]any{time.Now().Format(time.RFC3339)}, a...)...)
			f.Close()
		}
	}
	m, err := model.NewRegistry(cfg).Resolve(ctx, config.FastModel)
	if err != nil {
		logf("%s: %v", id, err)
		return 1
	}
	complete := func(ctx context.Context, req model.Request) (model.Reply, error) {
		req.Effort = m.LowEffort()
		req.OneShot = true
		return m.Complete(ctx, req)
	}
	code := 0
	for _, sid := range append(mem.Pending(config.Dir(), meta.Cwd, time.Hour), id) {
		s, err := session.Load(config.Dir(), sid)
		if err == nil {
			err = mem.Reflect(ctx, complete, s)
		}
		if err != nil {
			logf("%s: %v", sid, err)
			code = 1
		}
	}
	return code
}

func bareResume(args []string) ([]string, bool) {
	for i, a := range args {
		if a == "--" {
			break
		}
		if (a == "-r" || a == "--r") && (i == len(args)-1 || strings.HasPrefix(args[i+1], "-")) {
			return append(append([]string{}, args[:i]...), args[i+1:]...), true
		}
	}
	return args, false
}
