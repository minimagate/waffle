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
	Git          bool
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

func New(cfg config.Guard, repo string, judge *Judge) *Guard {
	g := &Guard{cfg: cfg, judge: judge}
	for _, a := range cfg.Allow {
		if strings.ContainsAny(a, " \t") || a == "*" || a == "bash" {
			g.Warnings = append(g.Warnings, fmt.Sprintf("guard: allow entry %q ignored: allow names external tools; every command goes to the judge", a))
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
	return tf.Commands
}

func trustKey(call Call, cwd string) []string {
	switch {
	case call.Tool == "bash":
		return []string{strings.TrimSpace(call.Command())}
	case call.Tool == "web_fetch":
		if u := call.URL(); u != "" {
			return []string{"web_fetch:" + u}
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
	vol := filepath.VolumeName(p)
	root := vol + string(filepath.Separator)
	rest := strings.Split(strings.TrimPrefix(p[len(vol):], string(filepath.Separator)), string(filepath.Separator))
	cur := root
	for hops := 0; len(rest) > 0; {
		c := rest[0]
		rest = rest[1:]
		switch c {
		case "", ".":
			continue
		case "..":
			if cur != root {
				cur = filepath.Dir(cur)
			}
			continue
		}
		next := filepath.Join(cur, c)
		fi, err := os.Lstat(next)
		if err != nil {
			return filepath.Join(append([]string{next}, rest...)...)
		}
		if fi.Mode()&os.ModeSymlink == 0 {
			cur = next
			continue
		}
		target, err := os.Readlink(next)
		if hops++; err != nil || hops > 40 {
			return "/dev/null/unresolved"
		}
		if filepath.IsAbs(target) {
			v := filepath.VolumeName(target)
			cur, target = v+string(filepath.Separator), target[len(v):]
		}
		rest = append(strings.Split(target, string(filepath.Separator)), rest...)
	}
	return cur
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
		if !isASCII(path) {
			return g.judgeCall(ctx, call, gc, "the path has non-ASCII characters, which the file system can fold onto another name, such as waffle's own configuration")
		}
		if scratch := resolvePath(gc.Cwd, gc.Scratch); gc.Scratch != "" && inside(scratch, path) && !g.protectedInRepo(scratch, path) {
			return Decision{Allow: true, By: "scratch"}
		}
		if gc.Git && !holdsHome(gc.Root) && inside(gc.Root, path) && !g.protectedInRepo(gc.Root, path) {
			return Decision{Allow: true, By: "repo"}
		}
		if g.trusted(trustKey(call, gc.Cwd)...) {
			return Decision{Allow: true, By: "trust"}
		}
		return g.judgeCall(ctx, call, gc, "")
	case tool.Exec:
		if call.Tool != "bash" {
			if mode == Plan {
				return g.judgeCall(ctx, call, gc, planNote)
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
		if mode == Auto && g.trusted(trustKey(call, gc.Cwd)...) {
			return Decision{Allow: true, By: "trust"}
		}
		if mode == Plan {
			return g.judgeCall(ctx, call, gc, planNote)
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

func holdsHome(root string) bool {
	home, err := os.UserHomeDir()
	return err != nil || inside(root, realPath(home))
}

const planNote = "plan mode is on: the user wants investigation only, so allow this only if it reads and changes nothing, on disk or anywhere else"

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
	cmd = strings.ToLower(cmd)
	for _, pr := range protected {
		for _, form := range []string{pr, strings.Replace(pr, home, "~", 1), strings.Replace(pr, home, "$HOME", 1)} {
			if strings.Contains(cmd, strings.ToLower(form)) {
				return true
			}
		}
	}
	return strings.Contains(cmd, ".config/waffle") || strings.Contains(cmd, "share/waffle/trust")
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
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
