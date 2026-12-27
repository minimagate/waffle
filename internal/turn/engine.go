package turn

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/minimagate/waffle/internal/agent"
	"github.com/minimagate/waffle/internal/client"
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
	"github.com/minimagate/waffle/internal/worktree"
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
	Live      *live.Entry
	Worktrees *tool.Worktrees
	Cwd       string
	Tier      string
	Headless  bool
	Reflect   func(session string)
}

type Engine struct {
	opt          deps
	events       chan client.Event
	prompt       string
	context      string
	env          *tool.Env
	scratch      string
	warnings     []string
	extMu        sync.Mutex
	extDone      bool
	closed       sync.Once
	emitMu       sync.RWMutex
	eventsClosed bool

	mu           sync.Mutex
	tools        *tool.Set
	model        *model.Model
	mode         guard.Mode
	running      bool
	isClosed     bool
	cancel       context.CancelFunc
	overrides    map[uint64]context.CancelFunc
	nextOverride uint64
	steering     []model.Block
	followUps    []client.Input
	lastBlocked  *guard.Call
	actions      []string
	totalDenied  int
	usage        client.Usage
	done         chan struct{}
	bg           context.Context
	stopAgents   context.CancelFunc
	agents       sync.WaitGroup
	jobs         *tool.Jobs
	children     []*session.Session
	worktree     string
}

func newEngine(ctx context.Context, opt deps) (*Engine, error) {
	m, err := opt.Registry.Resolve(ctx, opt.Tier)
	if err != nil {
		return nil, err
	}
	e := &Engine{
		opt:       opt,
		events:    make(chan client.Event, 4096),
		model:     m,
		mode:      guard.Auto,
		overrides: map[uint64]context.CancelFunc{},
	}
	e.bg, e.stopAgents = context.WithCancel(context.Background())
	e.jobs = tool.NewJobs()
	e.scratch = filepath.Join(opt.Session.Folder(), "scratch")
	if err := os.MkdirAll(e.scratch, 0o755); err != nil {
		return nil, err
	}
	e.env = e.newEnv(opt.Session)
	e.env.Agent = e.spawn
	e.env.Snapshot = e.snapshot
	if main := opt.Knowledge.Repo.MainCheckout(); main != "" {
		if c, ok := worktree.Locate(opt.Cwd); ok && c.Main == main && worktree.Name(main, c.Root) != "" {
			e.worktree = c.Root
		}
	}
	e.tools = tool.NewSet(e.builtin()...)
	var agents []string
	for _, d := range opt.Agents.List() {
		agents = append(agents, d.Name+": "+d.Description)
	}
	source := "startup"
	if len(opt.Session.Messages()) > 0 {
		source = "resume"
	}
	start := opt.Hooks.Run(ctx, hook.Payload{Event: hook.SessionStart, Session: opt.Session.ID, Transcript: opt.Session.Path(), Cwd: opt.Cwd, Source: source})
	e.warnings = append(e.warnings, start.Errors...)
	st := knowledge.Setting{
		Cwd: opt.Cwd, Scratch: e.scratch, Agents: agents, Hooks: start.Context, Sessions: e.sessionsBrief(ctx),
	}
	if opt.Config.Memory.On() {
		st.Memory = opt.Memory.Prompt()
	}
	e.prompt, e.context = opt.Knowledge.MainPrompt(st), knowledge.SessionContext(st)
	e.usage.ContextMax = e.threshold(m)
	e.restoreUsage()
	return e, nil
}

func (e *Engine) newEnv(s *session.Session) *tool.Env {
	env := tool.NewEnv(e.opt.Cwd, s.Folder())
	env.Snapshot = s.SaveSnapshot
	env.Skills = e.opt.Knowledge
	env.Memory = e.opt.Memory
	env.Ask = e.askPage
	if e.env != nil {
		env.Search = e.env.Search
	} else {
		env.Search = tool.NewSearcher(e.opt.Config.Web.Search())
	}
	env.OnBgDone = e.backgroundDone
	env.Jobs = e.jobs
	env.Live = e.opt.Live
	env.Worktrees = e.opt.Worktrees
	return env
}

func (e *Engine) Aliases() [][2]string {
	var out [][2]string
	for _, a := range e.opt.Registry.Aliases() {
		slug, _, _ := e.opt.Registry.Slug(a)
		out = append(out, [2]string{a, slug})
	}
	return out
}

func (e *Engine) builtin() []tool.Tool {
	cfg := e.opt.Config
	coordinate := cfg.Sessions.On() && e.opt.Knowledge.Repo.MainCheckout() != ""
	var out []tool.Tool
	for _, t := range tool.Builtin(e.opt.Agents.Names()...) {
		name := t.Name()
		switch {
		case cfg.ToolDisabled(name):
		case (name == "skill_list" || name == "skill_load") && len(e.opt.Knowledge.Skills()) == 0:
		case name == "agent" && len(e.opt.Agents.Names()) == 0:
		case name == "web_search" && e.env.Search == nil:
		case (name == "memory" || name == "recall") && !cfg.Memory.On():
		case (name == "sessions" || name == "worktree") && !coordinate:
		default:
			out = append(out, t)
		}
	}
	return out
}

func (e *Engine) Warnings() []string { return e.warnings }

func (e *Engine) Scratch() string { return e.scratch }

func (e *Engine) Memory() *memory.Memory { return e.opt.Memory }

func (e *Engine) Events() <-chan client.Event { return e.events }

func (e *Engine) Session() *session.Session { return e.opt.Session }

func (e *Engine) Prompt() string { return e.prompt + "\n" + e.context }

func (e *Engine) emit(ev client.Event) {
	e.emitMu.RLock()
	defer e.emitMu.RUnlock()
	if e.eventsClosed {
		return
	}
	select {
	case e.events <- ev:
	case <-e.bg.Done():
	}
}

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

const (
	planOn  = "<waffle>Plan mode is on: investigate with read-only tools and propose a plan. Edits and commands that change anything are blocked until the user switches to auto.</waffle>"
	planOff = "<waffle>Plan mode is off: edits and commands run again.</waffle>"
)

func toldPlan(msgs []model.Message) bool {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role != model.User {
			continue
		}
		for j := len(msgs[i].Blocks) - 1; j >= 0; j-- {
			switch msgs[i].Blocks[j].Text {
			case planOn:
				return true
			case planOff:
				return false
			}
		}
	}
	return false
}

func (e *Engine) modeNote() []model.Block {
	plan := e.Mode() == guard.Plan
	if plan == toldPlan(e.opt.Session.Messages()) {
		return nil
	}
	if plan {
		return []model.Block{{Type: model.Text, Text: planOn}}
	}
	return []model.Block{{Type: model.Text, Text: planOff}}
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

func (e *Engine) agentBlock(name string) []model.Block {
	if name == "" {
		return nil
	}
	if def, ok := e.opt.Agents.Get(name); ok {
		return []model.Block{{Type: model.Text, Text: fmt.Sprintf("<waffle>The user addressed @%s: call the agent tool with name %q and the user's task as a complete brief, then relay its answer.</waffle>", name, def.Name)}}
	}
	return nil
}

func (e *Engine) Submit(in client.Input) {
	e.mu.Lock()
	if e.isClosed {
		e.mu.Unlock()
		return
	}
	if e.running {
		e.steering = append(e.steering, in.Blocks...)
		e.steering = append(e.steering, e.agentBlock(in.Agent)...)
		e.mu.Unlock()
		return
	}
	e.startLocked(in)
	e.mu.Unlock()
}

func (e *Engine) FollowUp(in client.Input) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.isClosed {
		return
	}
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
	for id, fn := range e.overrides {
		fn()
		delete(e.overrides, id)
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
		e.mu.Lock()
		e.isClosed = true
		e.mu.Unlock()
		e.stopAgents()
		e.Cancel()
		e.jobs.StopAll()
		e.Wait()
		e.agents.Wait()
		e.mu.Lock()
		for _, c := range e.children {
			_ = c.Close()
		}
		e.mu.Unlock()
		if e.opt.MCP != nil {
			e.opt.MCP.Close()
		}
		if e.opt.Live != nil {
			e.opt.Live.Leave()
		}
		e.emitMu.Lock()
		e.eventsClosed = true
		close(e.events)
		e.emitMu.Unlock()
	})
}

func (e *Engine) startLocked(in client.Input) {
	e.lastBlocked = nil
	ctx, cancel := context.WithCancel(context.Background())
	e.running = true
	e.cancel = cancel
	done := make(chan struct{})
	e.done = done
	go func() {
		end, err := e.run(ctx, in)
		cancel()
		e.emit(client.Event{Kind: client.TurnEnd, End: end, Err: err})
		e.mu.Lock()
		e.cancel = nil
		if !e.isClosed {
			said := slices.ContainsFunc(e.steering, model.Block.Said)
			switch {
			case said || end != client.EndCancelled && len(e.steering) > 0:
				e.startLocked(client.Input{Kind: client.Message})
				close(done)
				e.mu.Unlock()
				return
			case end != client.EndCancelled && len(e.followUps) > 0:
				next := e.followUps[0]
				e.followUps = e.followUps[1:]
				e.startLocked(next)
				close(done)
				e.mu.Unlock()
				return
			}
		}
		e.running = false
		close(done)
		e.mu.Unlock()
	}()
}

func (e *Engine) run(ctx context.Context, in client.Input) (string, error) {
	blocks := append(e.takeSteering(), in.Blocks...)
	blocks = append(blocks, e.agentBlock(in.Agent)...)
	if len(blocks) == 0 && ctx.Err() != nil {
		return client.EndCancelled, nil
	}
	blocks = append(blocks, e.modeNote()...)
	msg := model.Message{Role: model.User, Blocks: blocks}
	if _, err := e.opt.Session.AppendMessage(msg); err != nil {
		return client.EndError, err
	}
	e.emit(client.Event{Kind: client.TurnStart, Text: in.Text})
	e.setLive(func(r *live.Record) { r.State, r.Doing = live.Working, "" })
	defer e.setLive(func(r *live.Record) { r.State, r.Doing = live.Idle, "" })
	e.loadExternal(ctx)
	r := &runner{
		e:        e,
		sess:     e.opt.Session,
		env:      e.env,
		tools:    e.toolSet(),
		system:   e.prompt,
		context:  e.context,
		route:    e.opt.Session.ID,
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
	if e.bg.Err() != nil {
		return
	}
	text := backgroundNote(bd)
	e.emit(client.Event{Kind: client.BackgroundDone, Text: bd.Command, Reason: fmt.Sprintf("exit %d", bd.Code)})
	e.deliver(text)
}

func (e *Engine) deliver(text string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.isClosed {
		return
	}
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
