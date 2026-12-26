package guard

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
	"github.com/michelangelogubinelli/waffle/internal/config"
	"github.com/michelangelogubinelli/waffle/internal/tool"
)

type Mode string

const (
	Auto Mode = "auto"
	Plan Mode = "plan"
)

type Call struct {
	ID     string
	Tool   string
	Effect tool.Effect
	Args   json.RawMessage
}

func (c Call) Command() string {
	var in struct {
		Command string `json:"command"`
	}
	_ = json.Unmarshal(c.Args, &in)
	return in.Command
}

func (c Call) Path() string {
	var in struct {
		Path string `json:"path"`
		URL  string `json:"url"`
	}
	_ = json.Unmarshal(c.Args, &in)
	if in.Path != "" {
		return in.Path
	}
	return in.URL
}

type Context struct {
	UserMessages []string
	Actions      []string
	Cwd          string
	Root         string
	Repo         string
	Remote       string
	Branch       string
	Session      string
	Scratch      string
}

type Decision struct {
	Allow  bool
	Reason string
	By     string
}

type Guard struct {
	cfg       config.Guard
	allow     []string
	trustPath string
	mu        sync.Mutex
	trust     []string
	judge     *Judge
	Warnings  []string
	protected []string
}

type trustFile struct {
	Commands []string `toml:"commands"`
}

var interpreters = []string{"bash", "sh", "zsh", "fish", "python", "python3", "node", "ruby", "perl", "php", "deno", "bun", "eval", "exec", "env", "xargs", "sudo", "npx", "bunx", "uvx", "pipx", "docker", "kubectl", "ssh", "curl", "wget", "osascript", "open"}

func broad(pattern string) bool {
	p := strings.TrimSpace(pattern)
	head, _, hasStar := strings.Cut(p, "*")
	head = strings.TrimSpace(head)
	if !hasStar {
		return false
	}
	if head == "" {
		return true
	}
	first := strings.Fields(head)[0]
	for _, i := range interpreters {
		if first == i || strings.HasPrefix(first, i) && len(strings.Fields(head)) == 1 {
			return true
		}
	}
	return false
}

func New(cfg config.Guard, repo string, judge *Judge) *Guard {
	g := &Guard{cfg: cfg, judge: judge}
	for _, a := range cfg.Allow {
		if broad(a) {
			g.Warnings = append(g.Warnings, fmt.Sprintf("guard: allow rule %q dropped: it would let the agent run arbitrary code without the judge", a))
			continue
		}
		g.allow = append(g.allow, a)
	}
	g.trustPath = filepath.Join(config.DataDir(), "trust", repo+".toml")
	var tf trustFile
	if _, err := toml.DecodeFile(g.trustPath, &tf); err == nil {
		g.trust = tf.Commands
	}
	g.protected = []string{
		filepath.Dir(config.GlobalPath()),
		filepath.Join(config.DataDir(), "trust"),
	}
	return g
}

func (g *Guard) Trust() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.trust...)
}

func (g *Guard) AddTrust(call Call) error {
	var add []string
	if call.Effect == tool.Exec && call.Tool != "bash" {
		add = append(add, call.Tool)
	} else if call.Effect == tool.Exec {
		for _, p := range Split(call.Command()).Parts {
			add = append(add, p.Normalized())
		}
	} else {
		add = append(add, call.Tool+":"+call.Path())
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, a := range add {
		if a != "" && !containsStr(g.trust, a) {
			g.trust = append(g.trust, a)
		}
	}
	if err := os.MkdirAll(filepath.Dir(g.trustPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(g.trustPath)
	if err != nil {
		return err
	}
	defer f.Close()
	fmt.Fprintln(f, "# Commands I allowed always for this repo. Edit freely.")
	return toml.NewEncoder(f).Encode(trustFile{Commands: g.trust})
}

func containsStr(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func (g *Guard) matchAny(patterns []string, p Part) bool {
	for _, pat := range patterns {
		if Wildcard(pat, p.Normalized()) || Wildcard(pat, p.Text) {
			return true
		}
	}
	return false
}

func (g *Guard) denied(cmd string, parsed Parsed) string {
	for _, pat := range g.cfg.Deny {
		if Wildcard(pat, cmd) {
			return pat
		}
		for _, p := range parsed.Parts {
			if Wildcard(pat, p.Normalized()) || Wildcard(pat, p.Text) {
				return pat
			}
		}
	}
	return ""
}

func inside(root, path string) bool {
	if root == "" {
		return false
	}
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func resolvePath(cwd, p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		h, _ := os.UserHomeDir()
		p = filepath.Join(h, strings.TrimPrefix(p, "~"))
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(cwd, p)
	}
	p = filepath.Clean(p)
	if r, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
		p = filepath.Join(r, filepath.Base(p))
	}
	return p
}

func (g *Guard) Check(ctx context.Context, mode Mode, call Call, gc Context) Decision {
	switch call.Effect {
	case tool.Read:
		if call.Tool == "web_fetch" {
			if u, err := url.Parse(call.Path()); err == nil && len(u.RawQuery) > 0 {
				if mode == Plan {
					return Decision{Allow: true, By: "plan"}
				}
				return g.judgeCall(ctx, call, gc, "a URL with a query string can carry data out")
			}
		}
		return Decision{Allow: true, By: "read"}
	case tool.Agent:
		if mode == Plan {
			return Decision{Allow: true, By: "plan"}
		}
		return Decision{Allow: true, By: "agent"}
	case tool.Write:
		path := resolvePath(gc.Cwd, call.Path())
		for _, pr := range g.protected {
			if inside(pr, path) {
				return Decision{Allow: false, By: "deny", Reason: fmt.Sprintf("%s is waffle's own configuration; the agent never edits its own permissions", path)}
			}
		}
		if mode == Plan {
			return Decision{Allow: false, By: "plan", Reason: "plan mode: no edits. Investigate and propose; the user switches to auto (shift+tab) to build."}
		}
		if gc.Scratch != "" && inside(resolvePath(gc.Cwd, gc.Scratch), path) {
			return Decision{Allow: true, By: "scratch"}
		}
		if inside(gc.Root, path) && !g.protectedInRepo(gc.Root, path) {
			return Decision{Allow: true, By: "repo"}
		}
		if g.trusted(call.Tool + ":" + path) {
			return Decision{Allow: true, By: "trust"}
		}
		return g.judgeCall(ctx, call, gc, "")
	case tool.Exec:
		if call.Tool != "bash" {
			if mode == Plan {
				return Decision{Allow: false, By: "plan", Reason: "plan mode: tools that may change things are blocked. Investigate and propose; the user switches to auto (shift+tab) to build."}
			}
			if g.trusted(call.Tool) || g.matchTool(call.Tool) {
				return Decision{Allow: true, By: "trust"}
			}
			return g.judgeCall(ctx, call, gc, "")
		}
		cmd := call.Command()
		parsed := Split(cmd)
		if pat := g.denied(cmd, parsed); pat != "" {
			return Decision{Allow: false, By: "deny", Reason: fmt.Sprintf("matches the deny rule %q", pat)}
		}
		if touchesProtected(cmd, g.protected) {
			return Decision{Allow: false, By: "deny", Reason: "the command touches waffle's own configuration or trust list; the agent never edits its own permissions"}
		}
		if !parsed.Dynamic && len(parsed.Parts) > 0 {
			all := true
			by := "readonly"
			for _, p := range parsed.Parts {
				switch {
				case IsReadOnly(p):
				case !WritesFiles(p) && g.matchAny(g.allow, p):
					if by == "readonly" {
						by = "allow"
					}
				case mode == Auto && g.trusted(p.Normalized()):
					by = "trust"
				default:
					all = false
				}
				if !all {
					break
				}
			}
			if all {
				return Decision{Allow: true, By: by}
			}
		}
		if mode == Plan {
			return Decision{Allow: false, By: "plan", Reason: "plan mode: only read-only and allow-listed commands run. Investigate and propose; the user switches to auto (shift+tab) to build."}
		}
		return g.judgeCall(ctx, call, gc, "")
	}
	return Decision{Allow: false, By: "deny", Reason: "unknown effect"}
}

func (g *Guard) protectedInRepo(root, path string) bool {
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	rel, _ := filepath.Rel(root, path)
	first := strings.Split(filepath.ToSlash(rel), "/")[0]
	return first == ".git" || first == ".waffle"
}

func touchesProtected(cmd string, protected []string) bool {
	home, _ := os.UserHomeDir()
	for _, pr := range protected {
		short := strings.Replace(pr, home, "~", 1)
		if strings.Contains(cmd, pr) || strings.Contains(cmd, short) || strings.Contains(cmd, strings.Replace(pr, home, "$HOME", 1)) {
			return true
		}
	}
	return strings.Contains(cmd, ".config/waffle") || strings.Contains(cmd, "share/waffle/trust")
}

func (g *Guard) matchTool(name string) bool {
	for _, p := range g.allow {
		if p == name || (strings.Contains(p, "*") && !strings.Contains(p, " ") && Wildcard(p, name)) {
			return true
		}
	}
	return false
}

func (g *Guard) trusted(s string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, t := range g.trust {
		if t == s || (strings.Contains(t, "*") && Wildcard(t, s)) {
			return true
		}
	}
	return false
}

func (g *Guard) judgeCall(ctx context.Context, call Call, gc Context, note string) Decision {
	if g.judge == nil {
		return Decision{Allow: false, By: "judge", Reason: "no judge is configured, so calls outside the rules are blocked"}
	}
	return g.judge.Decide(ctx, call, gc, note)
}
