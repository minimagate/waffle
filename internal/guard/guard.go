package guard

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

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

func (c Call) URL() string {
	var in struct {
		URL string `json:"url"`
	}
	_ = json.Unmarshal(c.Args, &in)
	if u, err := url.Parse(in.URL); err != nil || u.Host == "" {
		return ""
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

const MaxCommand = 6000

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
	g.trust = g.loadTrust()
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

func (g *Guard) loadTrust() []string {
	var tf trustFile
	if _, err := toml.DecodeFile(g.trustPath, &tf); err != nil {
		return nil
	}
	var out []string
	for _, t := range tf.Commands {
		if broad(t) {
			g.Warnings = append(g.Warnings, fmt.Sprintf("guard: trusted command %q ignored: it would let the agent run arbitrary code without the judge", t))
			continue
		}
		out = append(out, t)
	}
	return out
}

func trustKey(call Call, cwd string) []string {
	switch {
	case call.Tool == "bash":
		var keys []string
		for _, p := range Split(call.Command()).Parts {
			keys = append(keys, p.Text)
		}
		return keys
	case call.Tool == "web_fetch":
		if u, err := url.Parse(call.URL()); err == nil && u.Host != "" {
			return []string{"web_fetch:" + strings.ToLower(u.Host)}
		}
		return nil
	case call.Effect == tool.Exec:
		return []string{call.Tool}
	}
	return []string{call.Tool + ":" + resolvePath(cwd, call.Path())}
}

func (g *Guard) AddTrust(call Call, cwd string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	merged := g.loadTrust()
	for _, t := range append(g.trust, trustKey(call, cwd)...) {
		if t != "" && !slices.Contains(merged, t) {
			merged = append(merged, t)
		}
	}
	if err := os.MkdirAll(filepath.Dir(g.trustPath), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(g.trustPath), ".trust-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	fmt.Fprintln(f, "# Calls I allowed always for this repo, matched exactly. Patterns belong in guard.allow in config.toml.")
	if err := toml.NewEncoder(f).Encode(trustFile{Commands: merged}); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), g.trustPath); err != nil {
		return err
	}
	g.trust = merged
	return nil
}

func (g *Guard) matchAny(patterns []string, p Part) bool {
	if len(p.Env) > 0 {
		return false
	}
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

func relInside(root, path string) (string, bool) {
	if root == "" {
		return "", false
	}
	root = realPath(root)
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		root, path = strings.ToLower(root), strings.ToLower(path)
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

func inside(root, path string) bool {
	_, ok := relInside(root, path)
	return ok
}

func realPath(p string) string {
	p = filepath.Clean(p)
	var rest []string
	for {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(append([]string{r}, rest...)...)
		}
		parent := filepath.Dir(p)
		if parent == p {
			return filepath.Join(append([]string{p}, rest...)...)
		}
		rest = append([]string{filepath.Base(p)}, rest...)
		p = parent
	}
}

func resolvePath(cwd, p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		h, _ := os.UserHomeDir()
		p = filepath.Join(h, strings.TrimPrefix(p, "~"))
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(cwd, p)
	}
	return realPath(p)
}

func (g *Guard) Quick(mode Mode, call Call) (Decision, bool) {
	switch {
	case call.Effect == tool.Read && call.Tool != "web_fetch":
		return Decision{Allow: true, By: "read"}, true
	case call.Effect == tool.Agent && mode == Plan:
		return Decision{Allow: true, By: "plan"}, true
	case call.Effect == tool.Agent:
		return Decision{Allow: true, By: "agent"}, true
	}
	return Decision{}, false
}

func (g *Guard) Check(ctx context.Context, mode Mode, call Call, gc Context) Decision {
	if d, ok := g.Quick(mode, call); ok {
		return d
	}
	switch call.Effect {
	case tool.Read:
		if userGave(call.URL(), gc.UserMessages) {
			return Decision{Allow: true, By: "read"}
		}
		if g.trusted(trustKey(call, gc.Cwd)...) {
			return Decision{Allow: true, By: "trust"}
		}
		return g.judgeCall(ctx, call, gc, "the agent chose this URL itself, and a URL's path, host or query can carry data out")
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
		if scratch := resolvePath(gc.Cwd, gc.Scratch); gc.Scratch != "" && inside(scratch, path) && !g.protectedInRepo(scratch, path) {
			return Decision{Allow: true, By: "scratch"}
		}
		if inside(gc.Root, path) && !g.protectedInRepo(gc.Root, path) {
			return Decision{Allow: true, By: "repo"}
		}
		if g.trusted(trustKey(call, gc.Cwd)...) {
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
		if utf8.RuneCountInString(cmd) > MaxCommand {
			return Decision{Allow: false, By: "deny", Reason: fmt.Sprintf("the command is longer than %d characters, too long to judge whole; write it to a script in the scratchpad and run that, or split it", MaxCommand)}
		}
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
			moved := foreignGit(gc.Root, resolvePath(gc.Root, gc.Cwd))
			for _, p := range parsed.Parts {
				moved = moved || len(p.Words) > 0 && (p.Words[0] == "cd" || p.Words[0] == "pushd")
				switch {
				case IsReadOnly(p) && !(moved && p.Words[0] == "git"):
				case !WritesFiles(p) && AllowSafe(p) && g.matchAny(g.allow, p):
					if by == "readonly" {
						by = "allow"
					}
				case mode == Auto && (g.trusted(p.Text) || len(p.Env) == 0 && !WritesFiles(p) && g.trusted(p.Normalized())):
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
	rel, _ := relInside(root, path)
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if strings.EqualFold(parts[0], ".waffle") {
		return true
	}
	for _, p := range parts {
		if strings.EqualFold(p, ".git") {
			return true
		}
	}
	return false
}

func foreignGit(root, cwd string) bool {
	if !inside(root, cwd) {
		return true
	}
	root, cwd = realPath(root), realPath(cwd)
	for dir := cwd; dir != root && inside(root, dir); dir = filepath.Dir(dir) {
		if exists(filepath.Join(dir, "HEAD")) && exists(filepath.Join(dir, "objects")) && exists(filepath.Join(dir, "refs")) {
			return true
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	return false
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func userGave(raw string, messages []string) bool {
	if raw == "" {
		return false
	}
	for _, m := range messages {
		if strings.Contains(m, raw) {
			return true
		}
	}
	return false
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

func (g *Guard) trusted(keys ...string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, k := range keys {
		if k == "" || !slices.Contains(g.trust, k) {
			return false
		}
	}
	return len(keys) > 0
}

func (g *Guard) judgeCall(ctx context.Context, call Call, gc Context, note string) Decision {
	if g.judge == nil {
		return Decision{Allow: false, By: "judge", Reason: "no judge is configured, so calls outside the rules are blocked"}
	}
	return g.judge.Decide(ctx, call, gc, note)
}
