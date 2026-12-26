package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/michelangelogubinelli/waffle/internal/model"
)

type Effect string

const (
	Read  Effect = "read"
	Write Effect = "write"
	Exec  Effect = "exec"
	Agent Effect = "agent"
)

type Result struct {
	Content string
	IsError bool
	Diff    string
	Path    string
	Image   *model.Block
}

func Errorf(format string, a ...any) Result {
	return Result{Content: fmt.Sprintf(format, a...), IsError: true}
}

type Tool interface {
	Name() string
	Description() string
	Schema() json.RawMessage
	Effect() Effect
	Run(ctx context.Context, env *Env, input json.RawMessage) Result
}

type SkillInfo struct {
	Name        string
	Description string
	Dir         string
}

type Skills interface {
	All() []SkillInfo
	Load(name string) (body string, dir string, err error)
}

type Memory interface {
	Remember(scope, note string) (int, error)
	Forget(scope, text string) (int, error)
}

type Asker func(ctx context.Context, question, page string) (string, error)

type BackgroundDone struct {
	ID      string
	Command string
	Output  string
	Code    int
}

type Env struct {
	mu        sync.Mutex
	cwd       string
	Root      string
	DataDir   string
	reads     map[string]time.Time
	Snapshot  func(path string) error
	OnBgDone  func(BackgroundDone)
	Skills    Skills
	Memory    Memory
	Scratch   string
	Agent     func(ctx context.Context, input json.RawMessage) Result
	Ask       Asker
	Search    Searcher
	bgCount   int
	bgCancels []context.CancelFunc
}

func NewEnv(cwd, root, dataDir string) *Env {
	return &Env{cwd: cwd, Root: root, DataDir: dataDir, reads: map[string]time.Time{}}
}

func (e *Env) Cwd() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.cwd
}

func (e *Env) SetCwd(dir string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cwd = dir
}

func (e *Env) Abs(p string) string {
	p = expandHome(p)
	if !filepath.IsAbs(p) {
		p = filepath.Join(e.Cwd(), p)
	}
	return filepath.Clean(p)
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		h, _ := os.UserHomeDir()
		return filepath.Join(h, strings.TrimPrefix(p, "~"))
	}
	return p
}

func (e *Env) MarkRead(path string) {
	st, err := os.Stat(path)
	e.mu.Lock()
	defer e.mu.Unlock()
	if err == nil {
		e.reads[path] = st.ModTime()
	} else {
		e.reads[path] = time.Time{}
	}
}

func (e *Env) CheckFresh(path string) error {
	st, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	e.mu.Lock()
	t, ok := e.reads[path]
	e.mu.Unlock()
	if !ok {
		return fmt.Errorf("%s exists and was not read in this session: read it first", path)
	}
	if !st.ModTime().Equal(t) {
		return fmt.Errorf("%s changed on disk since it was read: read it again", path)
	}
	return nil
}

func (e *Env) StopBackground() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, c := range e.bgCancels {
		c()
	}
	e.bgCancels = nil
}

const OutputLimit = 30000

func Clip(s string) string {
	if len(s) <= OutputLimit {
		return s
	}
	head := s[:runeStart(s, OutputLimit*2/3)]
	tail := s[runeStart(s, len(s)-OutputLimit/3):]
	cut := len(s) - len(head) - len(tail)
	return fmt.Sprintf("%s\n\n[… %d characters cut …]\n\n%s", head, cut, tail)
}

func runeStart(s string, i int) int {
	for i > 0 && i < len(s) && !utf8.RuneStart(s[i]) {
		i--
	}
	return i
}

type capped struct {
	mu    sync.Mutex
	head  []byte
	tail  []byte
	total int
}

func (c *capped) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := len(p)
	c.total += n
	if room := OutputLimit - len(c.head); room > 0 {
		k := min(room, len(p))
		c.head = append(c.head, p[:k]...)
		p = p[k:]
	}
	c.tail = append(c.tail, p...)
	if extra := len(c.tail) - OutputLimit; extra > 0 {
		c.tail = append(c.tail[:0], c.tail[extra:]...)
	}
	return n, nil
}

func (c *capped) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	kept := len(c.head) + len(c.tail)
	if cut := c.total - kept; cut > 0 {
		tail := c.tail
		for len(tail) > 0 && !utf8.RuneStart(tail[0]) {
			tail = tail[1:]
		}
		return string(c.head) + fmt.Sprintf("\n\n[… %d bytes cut …]\n\n", cut) + string(tail)
	}
	return string(c.head) + string(c.tail)
}

func Schema(props string, required ...string) json.RawMessage {
	req, _ := json.Marshal(required)
	if required == nil {
		req = []byte("[]")
	}
	return json.RawMessage(`{"type":"object","properties":{` + props + `},"required":` + string(req) + `,"additionalProperties":false}`)
}

func decode(input json.RawMessage, v any) error {
	if len(input) == 0 {
		input = json.RawMessage("{}")
	}
	if err := json.Unmarshal(input, v); err != nil {
		return fmt.Errorf("invalid arguments: %v", err)
	}
	return nil
}

type Set struct {
	list   []Tool
	byName map[string]Tool
}

func NewSet(tools ...Tool) *Set {
	s := &Set{byName: map[string]Tool{}}
	for _, t := range tools {
		s.list = append(s.list, t)
		s.byName[t.Name()] = t
	}
	return s
}

func (s *Set) Get(name string) (Tool, bool) {
	t, ok := s.byName[name]
	return t, ok
}

func (s *Set) List() []Tool { return s.list }

func (s *Set) Only(names []string) *Set {
	var keep []Tool
	for _, n := range names {
		if t, ok := s.byName[n]; ok {
			keep = append(keep, t)
		}
	}
	return NewSet(keep...)
}

func (s *Set) Without(names ...string) *Set {
	var keep []Tool
	for _, t := range s.list {
		drop := false
		for _, n := range names {
			if t.Name() == n {
				drop = true
			}
		}
		if !drop {
			keep = append(keep, t)
		}
	}
	return NewSet(keep...)
}

func (s *Set) Schemas() []model.ToolSchema {
	var out []model.ToolSchema
	for _, t := range s.list {
		out = append(out, model.ToolSchema{Name: t.Name(), Description: t.Description(), Parameters: t.Schema()})
	}
	return out
}

func Builtin(agents ...string) []Tool {
	return []Tool{
		ReadTool{}, GlobTool{}, GrepTool{}, WriteTool{}, EditTool{}, BashTool{},
		SkillListTool{}, SkillLoadTool{}, WebSearchTool{}, WebFetchTool{}, TodoTool{}, MemoryTool{}, AgentTool{Names: agents},
	}
}

type callKey struct{}

func WithCallID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, callKey{}, id)
}

func CallID(ctx context.Context) string {
	id, _ := ctx.Value(callKey{}).(string)
	return id
}
