package turn

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/michelangelogubinelli/waffle/internal/agent"
	"github.com/michelangelogubinelli/waffle/internal/client"
	"github.com/michelangelogubinelli/waffle/internal/config"
	"github.com/michelangelogubinelli/waffle/internal/guard"
	"github.com/michelangelogubinelli/waffle/internal/hook"
	"github.com/michelangelogubinelli/waffle/internal/knowledge"
	"github.com/michelangelogubinelli/waffle/internal/mcp"
	"github.com/michelangelogubinelli/waffle/internal/memory"
	"github.com/michelangelogubinelli/waffle/internal/model"
	"github.com/michelangelogubinelli/waffle/internal/session"
	"github.com/michelangelogubinelli/waffle/internal/tool"
)

const (
	maxConsecutiveDenials = 3
	maxTotalDenials       = 20
)

type deps struct {
	Config    config.Config
	Registry  *model.Registry
	Knowledge *knowledge.Knowledge
	Memory    *memory.Memory
	Agents    *agent.Catalog
	Guard     *guard.Guard
	Hooks     *hook.Hooks
	MCP       *mcp.Hub
	Session   *session.Session
	Cwd       string
	Tier      string
	Headless  bool
	Reflect   func(session string)
}

type Engine struct {
	opt      deps
	events   chan client.Event
	prompt   string
	env      *tool.Env
	scratch  string
	warnings []string
	extMu    sync.Mutex
	extDone  bool
	closed   sync.Once

	mu          sync.Mutex
	tools       *tool.Set
	model       *model.Model
	mode        guard.Mode
	running     bool
	cancel      context.CancelFunc
	steering    []model.Block
	followUps   []client.Input
	blocked     map[string]guard.Call
	lastBlocked string
	actions     []string
	totalDenied int
	usage       client.Usage
	done        chan struct{}
	bg          context.Context
	stopAgents  context.CancelFunc
	agents      sync.WaitGroup
	jobs        *tool.Jobs
	children    []*session.Session
}

func newEngine(ctx context.Context, opt deps) (*Engine, error) {
	m, err := opt.Registry.Resolve(ctx, opt.Tier)
	if err != nil {
		return nil, err
	}
	e := &Engine{
		opt:     opt,
		events:  make(chan client.Event, 4096),
		model:   m,
		mode:    guard.Auto,
		blocked: map[string]guard.Call{},
	}
	e.bg, e.stopAgents = context.WithCancel(context.Background())
	e.jobs = tool.NewJobs()
	e.scratch = filepath.Join(opt.Session.Folder(), "scratch")
	if err := os.MkdirAll(e.scratch, 0o755); err != nil {
		return nil, err
	}
	e.env = e.newEnv(opt.Session)
	e.env.Agent = e.spawn
	e.tools = tool.NewSet(tool.Builtin(opt.Agents.Names()...)...)
	var agents []string
	for _, d := range opt.Agents.List() {
		agents = append(agents, d.Name+": "+d.Description)
	}
	start := opt.Hooks.Run(ctx, hook.Payload{Event: hook.SessionStart, Session: opt.Session.ID, Cwd: opt.Cwd})
	e.warnings = append(e.warnings, start.Errors...)
	e.prompt = opt.Knowledge.MainPrompt(knowledge.Setting{
		Cwd: opt.Cwd, Scratch: e.scratch, Agents: agents, Memory: opt.Memory.Prompt(), Hooks: start.Context,
	})
	e.usage.ContextMax = e.threshold(m)
	e.restoreUsage()
	return e, nil
}

func (e *Engine) newEnv(s *session.Session) *tool.Env {
	env := tool.NewEnv(e.opt.Cwd, e.opt.Knowledge.Repo.Root, s.Folder())
	env.Snapshot = s.SaveSnapshot
	env.Skills = e.opt.Knowledge
	env.Memory = e.opt.Memory
	env.Scratch = e.scratch
	env.Ask = e.askPage
	key, _ := config.Key(e.opt.Config.Web.KeyEnv, e.opt.Config.Web.KeyCmd)
	env.Search = tool.NewSearcher(e.opt.Config.Web.Search, key)
	env.OnBgDone = e.backgroundDone
	env.Jobs = e.jobs
	return env
}

func (e *Engine) Warnings() []string { return e.warnings }

func (e *Engine) Scratch() string { return e.scratch }

func (e *Engine) Memory() *memory.Memory { return e.opt.Memory }

func (e *Engine) Events() <-chan client.Event { return e.events }

func (e *Engine) Session() *session.Session { return e.opt.Session }

func (e *Engine) Prompt() string { return e.prompt }

func (e *Engine) emit(ev client.Event) { e.events <- ev }

func (e *Engine) Model() *model.Model {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.model
}

func (e *Engine) Mode() guard.Mode {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.mode
}

func (e *Engine) SetMode(m guard.Mode) {
	e.mu.Lock()
	e.mode = m
	e.mu.Unlock()
	_, _ = e.opt.Session.Append(session.Marker, session.MarkerData{Type: session.MarkMode, Text: string(m)})
}

func (e *Engine) Running() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

func (e *Engine) Queued() (steering []string, followUps []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, b := range e.steering {
		if b.Said() {
			steering = append(steering, b.Text)
		}
	}
	for _, f := range e.followUps {
		followUps = append(followUps, f.Text)
	}
	return
}

func (e *Engine) SetTier(ctx context.Context, tier string) error {
	m, err := e.opt.Registry.Resolve(ctx, tier)
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.model = m
	e.usage.ContextMax = e.threshold(m)
	e.mu.Unlock()
	_, err = e.opt.Session.Append(session.Marker, session.MarkerData{Type: session.MarkModel, Text: tier})
	return err
}

func (e *Engine) Submit(in client.Input) {
	e.mu.Lock()
	if e.running {
		e.steering = append(e.steering, in.Blocks...)
		e.mu.Unlock()
		return
	}
	e.startLocked(in)
	e.mu.Unlock()
}

func (e *Engine) FollowUp(in client.Input) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.running {
		e.startLocked(in)
		return
	}
	e.followUps = append(e.followUps, in)
}

func (e *Engine) Cancel() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cancel != nil {
		e.cancel()
	}
	var back []string
	var keep []model.Block
	skip := false
	for _, b := range e.steering {
		switch {
		case b.Said():
			back = append(back, b.Text)
			skip = true
		case skip && b.Path != "":
		default:
			keep = append(keep, b)
			skip = false
		}
	}
	e.steering = keep
	for _, f := range e.followUps {
		back = append(back, f.Text)
	}
	e.followUps = nil
	return back
}

func (e *Engine) Wait() {
	for {
		e.mu.Lock()
		d := e.done
		e.mu.Unlock()
		if d == nil {
			return
		}
		<-d
		e.mu.Lock()
		same := e.done == d
		e.mu.Unlock()
		if same {
			return
		}
	}
}

func (e *Engine) Close() {
	e.closed.Do(func() {
		e.stopAgents()
		e.Cancel()
		e.agents.Wait()
		e.Wait()
		e.jobs.StopAll()
		e.mu.Lock()
		for _, c := range e.children {
			_ = c.Close()
		}
		e.mu.Unlock()
		if e.opt.MCP != nil {
			e.opt.MCP.Close()
		}
	})
}

func (e *Engine) startLocked(in client.Input) {
	e.blocked, e.lastBlocked = map[string]guard.Call{}, ""
	ctx, cancel := context.WithCancel(context.Background())
	e.running = true
	e.cancel = cancel
	done := make(chan struct{})
	e.done = done
	go func() {
		end, err := e.run(ctx, in)
		cancel()
		e.mu.Lock()
		e.cancel = nil
		e.mu.Unlock()
		e.emit(client.Event{Kind: client.TurnEnd, End: end, Err: err})
		close(done)
		e.mu.Lock()
		defer e.mu.Unlock()
		said := slices.ContainsFunc(e.steering, model.Block.Said)
		switch {
		case said || end != client.EndCancelled && len(e.steering) > 0:
			e.startLocked(client.Input{Kind: client.Message})
		case end != client.EndCancelled && len(e.followUps) > 0:
			next := e.followUps[0]
			e.followUps = e.followUps[1:]
			e.startLocked(next)
		default:
			e.running = false
		}
	}()
}

func (e *Engine) run(ctx context.Context, in client.Input) (string, error) {
	blocks := append(e.takeSteering(), in.Blocks...)
	if in.Agent != "" {
		if def, ok := e.opt.Agents.Get(in.Agent); ok {
			blocks = append(blocks, model.Block{Type: model.Text, Text: fmt.Sprintf("<waffle>The user addressed @%s: call the agent tool with name %q and the user's task as a complete brief, then relay its answer.</waffle>", in.Agent, def.Name)})
		}
	}
	msg := model.Message{Role: model.User, Blocks: blocks}
	if _, err := e.opt.Session.AppendMessage(msg); err != nil {
		return client.EndError, err
	}
	e.emit(client.Event{Kind: client.TurnStart, Text: in.Text})
	e.loadExternal(ctx)
	r := &runner{
		e:        e,
		sess:     e.opt.Session,
		env:      e.env,
		tools:    e.toolSet(),
		system:   e.prompt,
		getModel: e.Model,
		main:     true,
		used:     e.Usage().Context,
		steer:    func(bool) []model.Block { return e.takeSteering() },
	}
	end, err := r.loop(ctx)
	e.saveUsage()
	return end, err
}

func backgroundNote(bd tool.BackgroundDone) string {
	return fmt.Sprintf("<waffle>Background command %s finished with exit %d: %s\nOutput: %s</waffle>", bd.ID, bd.Code, bd.Command, bd.Output)
}

func (e *Engine) note(text string) {
	blocks := []model.Block{{Type: model.Text, Text: text}}
	e.mu.Lock()
	if e.running {
		e.steering = append(e.steering, blocks...)
		e.mu.Unlock()
		return
	}
	e.mu.Unlock()
	_, _ = e.opt.Session.AppendMessage(model.Message{Role: model.User, Blocks: blocks})
}

func (e *Engine) backgroundDone(bd tool.BackgroundDone) {
	text := backgroundNote(bd)
	e.emit(client.Event{Kind: client.BackgroundDone, Text: bd.Command, Reason: fmt.Sprintf("exit %d", bd.Code)})
	e.deliver(text)
}

func (e *Engine) deliver(text string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running {
		e.steering = append(e.steering, model.Block{Type: model.Text, Text: text})
		return
	}
	if e.opt.Headless {
		return
	}
	e.startLocked(client.Input{Kind: client.Message, Text: "", Blocks: []model.Block{{Type: model.Text, Text: text}}})
}

func (e *Engine) takeSteering() []model.Block {
	e.mu.Lock()
	s := e.steering
	e.steering = nil
	e.mu.Unlock()
	own := 0
	for _, b := range s {
		if b.Said() {
			e.emit(client.Event{Kind: client.Steered, Text: b.Text})
			own++
		}
	}
	if own == 0 && len(s) > 0 {
		e.emit(client.Event{Kind: client.Steered})
	}
	return s
}

func (e *Engine) Repo() knowledge.Repo { return e.opt.Knowledge.Repo }
