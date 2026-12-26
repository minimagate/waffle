package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/michelangelogubinelli/waffle/internal/agent"
	"github.com/michelangelogubinelli/waffle/internal/client"
	"github.com/michelangelogubinelli/waffle/internal/config"
	"github.com/michelangelogubinelli/waffle/internal/guard"
	"github.com/michelangelogubinelli/waffle/internal/hook"
	"github.com/michelangelogubinelli/waffle/internal/knowledge"
	"github.com/michelangelogubinelli/waffle/internal/mcp"
	"github.com/michelangelogubinelli/waffle/internal/model"
	"github.com/michelangelogubinelli/waffle/internal/session"
	"github.com/michelangelogubinelli/waffle/internal/tool"
)

const (
	MaxConsecutiveDenials = 3
	MaxTotalDenials       = 20
)

type Options struct {
	Config    config.Config
	Registry  *model.Registry
	Knowledge *knowledge.Knowledge
	Agents    *agent.Catalog
	Guard     *guard.Guard
	Hooks     *hook.Hooks
	MCP       *mcp.Hub
	Session   *session.Session
	Cwd       string
	Tier      string
	Headless  bool
}

type Engine struct {
	opt      Options
	events   chan client.Event
	prompt   string
	env      *tool.Env
	scratch  string
	warnings []string
	external sync.Once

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
	consecutive int
	totalDenied int
	usage       client.Usage
	done        chan struct{}
	wg          sync.WaitGroup
	bg          context.Context
	stopAgents  context.CancelFunc
	agents      sync.WaitGroup
}

func New(ctx context.Context, opt Options) (*Engine, error) {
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
	e.scratch = filepath.Join(opt.Session.DataDir(), "scratch")
	if err := os.MkdirAll(e.scratch, 0o755); err != nil {
		return nil, err
	}
	e.env = e.newEnv(opt.Session)
	e.env.Agent = e.spawn
	e.tools = tool.NewSet(tool.Builtin()...)
	var agents []string
	for _, d := range opt.Agents.List() {
		agents = append(agents, d.Name+": "+d.Description)
	}
	start := opt.Hooks.Run(ctx, hook.Payload{Event: hook.SessionStart, Session: opt.Session.ID, Cwd: opt.Cwd})
	e.warnings = append(e.warnings, start.Errors...)
	e.prompt = opt.Knowledge.MainPrompt(knowledge.Setting{
		Cwd: opt.Cwd, Scratch: e.scratch, Agents: agents, Recent: recentSessions(opt.Session, opt.Cwd), Hooks: start.Context,
	})
	e.usage.ContextMax = m.Facts.Context
	e.restoreUsage()
	return e, nil
}

func (e *Engine) newEnv(s *session.Session) *tool.Env {
	env := tool.NewEnv(e.opt.Cwd, e.opt.Knowledge.Repo.Root, s.DataDir())
	env.Snapshot = s.SaveSnapshot
	env.Skills = e.opt.Knowledge
	env.Memory = e.opt.Knowledge.Memory
	env.Scratch = e.scratch
	env.Ask = e.askPage
	key, _ := config.Key(e.opt.Config.Web.KeyEnv, e.opt.Config.Web.KeyCmd)
	env.Search = tool.NewSearcher(e.opt.Config.Web.Search, key)
	env.OnBgDone = e.backgroundDone
	return env
}

func recentSessions(cur *session.Session, cwd string) []string {
	list, err := session.List(config.DataDir(), cwd)
	if err != nil {
		return nil
	}
	var out []string
	for _, s := range list {
		if s.ID == cur.ID || s.Title == "" {
			continue
		}
		out = append(out, s.Time.Local().Format("Mon 2 Jan 15:04")+": "+s.Title)
		if len(out) == 3 {
			break
		}
	}
	return out
}

func (e *Engine) Warnings() []string { return e.warnings }

func (e *Engine) Scratch() string { return e.scratch }

func (e *Engine) Memory() *knowledge.Memory { return e.opt.Knowledge.Memory }

func (e *Engine) Tools() []tool.Tool { return e.toolSet().List() }

func (e *Engine) toolSet() *tool.Set {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.tools
}

func (e *Engine) Servers() ([]mcp.Status, bool) {
	if e.opt.MCP == nil {
		return nil, true
	}
	return e.opt.MCP.Status(), e.opt.MCP.Ready()
}

func (e *Engine) loadExternal(ctx context.Context) {
	if e.opt.MCP == nil {
		return
	}
	e.external.Do(func() {
		quick, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		ext, err := e.opt.MCP.Wait(quick)
		cancel()
		if err != nil && ctx.Err() == nil {
			e.emit(client.Event{Kind: client.Notice, Text: "waiting for MCP servers"})
			ext, err = e.opt.MCP.Wait(ctx)
		}
		if err != nil {
			return
		}
		for _, st := range e.opt.MCP.Status() {
			if st.Err != nil {
				e.emit(client.Event{Kind: client.Notice, Text: fmt.Sprintf("MCP %s: %v", st.Name, st.Err)})
			}
		}
		e.mu.Lock()
		taken := map[string]bool{}
		for _, t := range e.tools.List() {
			taken[t.Name()] = true
		}
		all := e.tools.List()
		for _, t := range ext {
			if !taken[t.Name()] {
				all = append(all, t)
				taken[t.Name()] = true
			}
		}
		e.tools = tool.NewSet(all...)
		e.mu.Unlock()
	})
}

func (e *Engine) Commands() []knowledge.Command { return e.opt.Knowledge.Commands() }

func (e *Engine) Expand(text string) (string, bool) {
	cmd, _, _ := strings.Cut(strings.TrimSpace(text), " ")
	for _, c := range client.Commands {
		if c == cmd {
			return text, false
		}
	}
	return e.opt.Knowledge.Expand(text)
}

func (e *Engine) Events() <-chan client.Event { return e.events }
func (e *Engine) Session() *session.Session   { return e.opt.Session }
func (e *Engine) Prompt() string              { return e.prompt }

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
	_, _ = e.opt.Session.Append(session.Marker, session.MarkerData{Type: "mode", Text: string(m)})
}

func (e *Engine) Running() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

func (e *Engine) Usage() client.Usage {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.usage
}

func (e *Engine) Queued() (steering []string, followUps []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, b := range e.steering {
		if ownText(b) {
			steering = append(steering, b.Text)
		}
	}
	for _, f := range e.followUps {
		followUps = append(followUps, f.Text)
	}
	return
}

func (e *Engine) restoreUsage() {
	for _, en := range e.opt.Session.All() {
		if en.Kind != session.Marker {
			continue
		}
		var md session.MarkerData
		if err := json.Unmarshal(en.Data, &md); err != nil || md.Type != "usage" {
			continue
		}
		var u client.Usage
		if json.Unmarshal([]byte(md.Text), &u) == nil {
			e.usage.In, e.usage.Out, e.usage.Cost = u.In, u.Out, u.Cost
		}
	}
}

func (e *Engine) SetTier(ctx context.Context, tier string) error {
	m, err := e.opt.Registry.Resolve(ctx, tier)
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.model = m
	e.usage.ContextMax = m.Facts.Context
	e.mu.Unlock()
	_, err = e.opt.Session.Append(session.Marker, session.MarkerData{Type: "model", Text: tier})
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

func ownText(b model.Block) bool {
	return b.Type == model.Text && b.Path == "" && !strings.HasPrefix(b.Text, "<waffle>")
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
		case ownText(b):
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
	e.stopAgents()
	e.Cancel()
	e.agents.Wait()
	e.Wait()
	e.env.StopBackground()
	if e.opt.MCP != nil {
		e.opt.MCP.Close()
	}
}

func (e *Engine) startLocked(in client.Input) {
	ctx, cancel := context.WithCancel(context.Background())
	e.running = true
	e.cancel = cancel
	e.consecutive = 0
	done := make(chan struct{})
	e.done = done
	go func() {
		end, err := e.run(ctx, in)
		cancel()
		e.mu.Lock()
		e.running = false
		e.cancel = nil
		var next *client.Input
		switch {
		case end == client.EndCancelled:
		case len(e.steering) > 0:
			next = &client.Input{Kind: client.Message}
		case len(e.followUps) > 0:
			n := e.followUps[0]
			e.followUps = e.followUps[1:]
			next = &n
		}
		e.mu.Unlock()
		e.emit(client.Event{Kind: client.TurnEnd, End: end, Err: err})
		close(done)
		if next != nil {
			e.mu.Lock()
			if !e.running && len(next.Blocks)+len(e.steering) > 0 {
				e.startLocked(*next)
			}
			e.mu.Unlock()
		}
	}()
}

func (e *Engine) userMessages() []string {
	var out []string
	for _, en := range e.opt.Session.PathEntries() {
		m, ok := session.DecodeMessage(en)
		if !ok || m.Role != model.User {
			continue
		}
		var parts []string
		for _, b := range m.Blocks {
			if b.Type == model.Text && b.Path == "" && !strings.HasPrefix(b.Text, "<waffle>") {
				parts = append(parts, b.Text)
			}
		}
		if len(parts) > 0 {
			out = append(out, strings.Join(parts, "\n"))
		}
	}
	return out
}

func (e *Engine) guardContext(env *tool.Env, extra []string) guard.Context {
	repo := e.opt.Knowledge.Repo
	e.mu.Lock()
	acts := append(append([]string(nil), extra...), e.actions...)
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
		Repo:         repo.Name,
		Remote:       repo.Remote,
		Branch:       branch,
		Session:      e.opt.Session.ID,
		Scratch:      e.scratch,
	}
}

func (e *Engine) addUsage(m *model.Model, u model.Usage, contextTokens bool) {
	cost := m.Facts.Cost(u, time.Now())
	e.mu.Lock()
	e.usage.In += u.In
	e.usage.Out += u.Out
	e.usage.Cost += cost
	if contextTokens {
		e.usage.Context = u.In + u.Out
		e.usage.LastIn = u.In
	}
	snap := e.usage
	e.mu.Unlock()
	e.emit(client.Event{Kind: client.UsageUpdate, Usage: &snap})
}

func (e *Engine) AddJudgeUsage(u guard.Usage) {
	e.mu.Lock()
	e.usage.In += u.Usage.In
	e.usage.Out += u.Usage.Out
	e.usage.Cost += u.Cost
	snap := e.usage
	e.mu.Unlock()
	e.emit(client.Event{Kind: client.UsageUpdate, Usage: &snap})
}

func (e *Engine) saveUsage() {
	e.mu.Lock()
	u := e.usage
	e.mu.Unlock()
	b, _ := json.Marshal(u)
	_, _ = e.opt.Session.Append(session.Marker, session.MarkerData{Type: "usage", Text: string(b)})
}

func (e *Engine) run(ctx context.Context, in client.Input) (string, error) {
	blocks := append(e.takeSteering(), in.Blocks...)
	if in.Agent != "" {
		if _, ok := e.opt.Agents.Get(in.Agent); ok {
			blocks = append(blocks, model.Block{Type: model.Text, Text: fmt.Sprintf("<waffle>The user addressed @%s: call the agent tool with name %q and the user's task, then relay its answer.</waffle>", in.Agent, in.Agent)})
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
	}
	end, err := r.loop(ctx)
	e.saveUsage()
	return end, err
}

func (e *Engine) backgroundDone(bd tool.BackgroundDone) {
	text := fmt.Sprintf("<waffle>Background command %s finished with exit %d: %s\nOutput: %s</waffle>", bd.ID, bd.Code, bd.Command, bd.Output)
	e.emit(client.Event{Kind: client.BackgroundDone, Text: bd.Command, Output: bd.Output, Reason: fmt.Sprintf("exit %d", bd.Code)})
	e.deliver(text)
}

func (e *Engine) agentDone(name, answer string, err error) {
	if e.bg.Err() != nil {
		return
	}
	who := agent.DisplayName(name)
	text := fmt.Sprintf("<waffle>%s finished:\n\n%s</waffle>", who, answer)
	if err != nil {
		text = fmt.Sprintf("<waffle>%s stopped: %v\n\n%s</waffle>", who, err, answer)
	}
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
		if ownText(b) {
			e.emit(client.Event{Kind: client.Steered, Text: b.Text})
			own++
		}
	}
	if own == 0 && len(s) > 0 {
		e.emit(client.Event{Kind: client.Steered})
	}
	return s
}

func (e *Engine) Bang(ctx context.Context, command string) (string, error) {
	res := tool.BashTool{}.Run(ctx, e.env, mustArgs(map[string]any{"command": command}))
	text := fmt.Sprintf("I ran `%s` myself:\n\n```\n%s\n```", command, res.Content)
	_, err := e.opt.Session.AppendMessage(model.UserText(text))
	return res.Content, err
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
		if err := e.opt.Guard.AddTrust(call); err != nil {
			return err
		}
	}
	t, ok := e.toolSet().Get(call.Tool)
	if !ok {
		return fmt.Errorf("unknown tool %s", call.Tool)
	}
	go func() {
		ev := &client.Call{ID: call.ID + "-override", Name: call.Tool, Args: call.Args}
		e.emit(client.Event{Kind: client.ToolStart, Call: ev})
		res := t.Run(tool.WithCallID(context.Background(), ev.ID), e.env, call.Args)
		by := "you"
		if always {
			by = "you, always"
		}
		e.emit(client.Event{Kind: client.ToolEnd, Call: ev, Result: &client.Result{Content: res.Content, IsError: res.IsError, Diff: res.Diff, By: by}})
		how := "once"
		if always {
			how = "always for this repository"
		}
		text := fmt.Sprintf("<waffle>The user overrode the guard and allowed your blocked %s call (%s). It has now run. Result:\n%s</waffle>", call.Tool, how, tool.Clip(res.Content))
		e.mu.Lock()
		e.consecutive = 0
		if e.running {
			e.steering = append(e.steering, model.Block{Type: model.Text, Text: text})
			e.mu.Unlock()
			return
		}
		e.startLocked(client.Input{Kind: client.Message, Blocks: []model.Block{{Type: model.Text, Text: text}}})
		e.mu.Unlock()
	}()
	return nil
}

func (e *Engine) askPage(ctx context.Context, question, page string) (string, error) {
	m, err := e.opt.Registry.Resolve(ctx, "butter")
	if err != nil {
		return "", err
	}
	req := model.Request{
		System:   "You answer a question from one web page. Use only the page. Quote exact figures, names and dates. If the page does not answer it, say so. Keep it to one paragraph unless the question needs a list.",
		Messages: []model.Message{model.UserText("<page>\n" + page + "\n</page>\n\nQuestion: " + question)},
		Session:  e.opt.Session.ID + "-fetch",
		Effort:   lowEffort(m),
	}
	reply, err := m.Complete(ctx, req)
	e.addUsage(m, reply.Usage, false)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(reply.Text), nil
}

func lowEffort(m *model.Model) string {
	for _, l := range []string{"none", "minimal", "low"} {
		for _, f := range m.Facts.Efforts {
			if f == l {
				return l
			}
		}
	}
	return ""
}

func (e *Engine) Rewind() (session.Rewound, error) {
	if e.Running() {
		return session.Rewound{}, errors.New("waffle is working; press esc first")
	}
	return e.opt.Session.Rewind()
}

func (e *Engine) Branch(entryID string) (string, error) {
	en, ok := e.opt.Session.Get(entryID)
	if !ok {
		return "", errors.New("no such entry")
	}
	m, _ := session.DecodeMessage(en)
	return m.Text(), e.opt.Session.Branch(en.ParentID)
}

func (e *Engine) Fork(entryID string) (*session.Session, string, error) {
	en, ok := e.opt.Session.Get(entryID)
	if !ok {
		return nil, "", errors.New("no such entry")
	}
	m, _ := session.DecodeMessage(en)
	s, err := e.opt.Session.Fork(config.DataDir(), en.ParentID)
	return s, m.Text(), err
}

func (e *Engine) Agents() []agent.Definition { return e.opt.Agents.List() }

func (e *Engine) Repo() knowledge.Repo { return e.opt.Knowledge.Repo }

func (e *Engine) TrustPath() string {
	return filepath.Join(config.DataDir(), "trust", e.opt.Knowledge.Repo.Name+".toml")
}
