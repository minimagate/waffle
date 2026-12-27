package guard

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/tool"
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
	}
	_ = json.Unmarshal(c.Args, &in)
	return in.Path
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
	secret    []string
	homes     []string
}

const maxCommand = 6000

type trustFile struct {
	Commands []string `toml:"commands"`
}

func New(cfg config.Guard, repo string, judge *Judge) *Guard {
	g := &Guard{cfg: cfg, judge: judge}
	for _, a := range cfg.Allow {
		if strings.ContainsAny(a, " \t") || strings.Trim(a, "*") == "" || a == "bash" {
			g.Warnings = append(g.Warnings, fmt.Sprintf("guard: allow entry %q ignored: allow names external tools; every command goes to the judge", a))
			continue
		}
		g.allow = append(g.allow, a)
	}
	g.trustPath = config.TrustPath(repo)
	g.trust = g.loadTrust()
	for _, pr := range config.Protected() {
		g.protected = withReal(g.protected, pr)
	}
	g.secret = withReal(nil, config.CredentialsPath())
	g.homes = withReal(nil, config.Dir())
	return g
}

func (g *Guard) TrustPath() string { return g.trustPath }

func (g *Guard) Trusted(key string) bool { return g.trusted(key) }

func (g *Guard) TrustKey(key string) error { return g.addTrust(key) }

func (g *Guard) loadTrust() []string {
	var tf trustFile
	if _, err := toml.DecodeFile(g.trustPath, &tf); err != nil {
		return nil
	}
	return tf.Commands
}

func trustKey(call Call, cwd string) string {
	switch {
	case call.Tool == "bash":
		return "bash:" + strings.TrimSpace(call.Command())
	case call.Tool == "web_fetch":
		if u := call.URL(); u != "" {
			return "web_fetch:" + u
		}
		return ""
	case call.Effect == tool.Exec:
		return "tool:" + call.Tool
	}
	return call.Tool + ":" + resolvePath(cwd, call.Path())
}

func (g *Guard) AddTrust(call Call, cwd string) error { return g.addTrust(trustKey(call, cwd)) }

func (g *Guard) addTrust(key string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	merged := g.loadTrust()
	for _, t := range append(g.trust, key) {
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

func (g *Guard) denied(cmd string) string {
	parts := splitCommand(cmd)
	for _, pat := range g.cfg.Deny {
		if wildcard(pat, cmd) {
			return pat
		}
		for _, p := range parts {
			if wildcard(pat, p.normalized()) || wildcard(pat, p.Text) {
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
		root, path = foldName(root), foldName(path)
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

var ligatures = map[rune]string{'ß': "ss", 'ẞ': "ss", 'ﬀ': "ff", 'ﬁ': "fi", 'ﬂ': "fl", 'ﬃ': "ffi", 'ﬄ': "ffl", 'ﬅ': "st", 'ﬆ': "st"}

func foldName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if l, ok := ligatures[r]; ok {
			b.WriteString(l)
			continue
		}
		low := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f < low {
				low = f
			}
		}
		b.WriteRune(unicode.ToLower(low))
	}
	return b.String()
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

func (g *Guard) readsSecret(call Call, cwd string) bool {
	p := call.Path()
	if p == "" {
		return false
	}
	path := resolvePath(cwd, p)
	st, statErr := os.Stat(path)
	for _, s := range g.secret {
		if inside(s, path) {
			return true
		}
		if sst, err := os.Stat(s); statErr == nil && err == nil && os.SameFile(st, sst) {
			return true
		}
	}
	return false
}

func (g *Guard) Quick(mode Mode, call Call, cwd string) (Decision, bool) {
	switch {
	case call.Effect == tool.Read && (call.Tool == "read" || call.Tool == "grep") && g.readsSecret(call, cwd):
		return Decision{Allow: false, By: "deny", Reason: "waffle's credentials are the user's alone; the agent never reads them"}, true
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
	if d, ok := g.Quick(mode, call, gc.Cwd); ok {
		return d
	}
	switch call.Effect {
	case tool.Read:
		if userGave(call.URL(), gc.UserMessages) {
			return Decision{Allow: true, By: "read"}
		}
		if g.trusted(trustKey(call, gc.Cwd)) {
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
		if call.Tool == "worktree" && gc.Git {
			return Decision{Allow: true, By: "worktree"}
		}
		if !isASCII(path) {
			return g.judgeCall(ctx, call, gc, "the path has non-ASCII characters, which the file system can fold onto another name, such as waffle's own configuration")
		}
		if scratch := resolvePath(gc.Cwd, gc.Scratch); gc.Scratch != "" && inside(scratch, path) && !protectedInRepo(scratch, path) {
			return Decision{Allow: true, By: "scratch"}
		}
		if gc.Git && !holdsHome(gc.Root) && inside(gc.Root, path) && !protectedInRepo(gc.Root, path) {
			return Decision{Allow: true, By: "repo"}
		}
		if g.trusted(trustKey(call, gc.Cwd)) {
			return Decision{Allow: true, By: "trust"}
		}
		if gc.Git && inside(gc.Root, path) && repoSetup(gc.Root, path) {
			return g.judgeCall(ctx, call, gc, setupNote)
		}
		return g.judgeCall(ctx, call, gc, "")
	case tool.Exec:
		if call.Tool != "bash" {
			if mode == Plan {
				return g.judgeCall(ctx, call, gc, planNote)
			}
			if g.trusted(trustKey(call, gc.Cwd)) || g.matchTool(call.Tool) {
				return Decision{Allow: true, By: "trust"}
			}
			return g.judgeCall(ctx, call, gc, "")
		}
		cmd := call.Command()
		if utf8.RuneCountInString(cmd) > maxCommand {
			return Decision{Allow: false, By: "deny", Reason: fmt.Sprintf("the command is longer than %d characters, too long to judge whole; write it to a script in the scratchpad and run that, or split it", maxCommand)}
		}
		if pat := g.denied(cmd); pat != "" {
			return Decision{Allow: false, By: "deny", Reason: fmt.Sprintf("matches the deny rule %q", pat)}
		}
		if g.touchesProtected(cmd, gc.Cwd) {
			return Decision{Allow: false, By: "deny", Reason: "the command touches waffle's own configuration or trust list; the agent never edits its own permissions"}
		}
		if mode == Auto && g.trusted(trustKey(call, gc.Cwd)) {
			return Decision{Allow: true, By: "trust"}
		}
		if mode == Plan {
			return g.judgeCall(ctx, call, gc, planNote)
		}
		return g.judgeCall(ctx, call, gc, "")
	}
	return Decision{Allow: false, By: "deny", Reason: "unknown effect"}
}

const setupNote = "this changes waffle's setup for the repository (a command, agent, skill, setting or MCP server), which runs with the user's authority later; allow it only when the user asked for this change"

func repoSetup(root, path string) bool {
	rel, _ := relInside(root, path)
	parts := strings.Split(filepath.ToSlash(rel), "/")
	return strings.EqualFold(parts[0], ".waffle") || (len(parts) == 1 && strings.EqualFold(parts[0], ".mcp.json"))
}

func protectedInRepo(root, path string) bool {
	if repoSetup(root, path) {
		return true
	}
	rel, _ := relInside(root, path)
	parts := strings.Split(filepath.ToSlash(rel), "/")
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
		start := 0
		for {
			i := strings.Index(m[start:], raw)
			if i < 0 {
				break
			}
			end := start + i + len(raw)
			if urlEndsAt(m, end) {
				return true
			}
			start += i + 1
		}
	}
	return false
}

func urlEndsAt(s string, i int) bool {
	if i >= len(s) {
		return true
	}
	c := s[i]
	if strings.ContainsRune(" \t\r\n\"')]>`,;", rune(c)) {
		return true
	}
	if c == '.' {
		return i+1 >= len(s) || strings.ContainsRune(" \t\r\n\"')]>`,;", rune(s[i+1]))
	}
	return false
}

func withReal(list []string, p string) []string {
	list = append(list, p)
	if rp := realPath(p); rp != p && !slices.Contains(list, rp) {
		list = append(list, rp)
	}
	return list
}

var cdArg = regexp.MustCompile(`(?:^|[;&|(\s])(?:cd|pushd)(?:\s+([^\s;&|)]+)|\s*(?:[;&|)]|$))`)

func wordsOf(cmd string) []string {
	return strings.FieldsFunc(cmd, func(r rune) bool { return strings.ContainsRune(" \t\n;&|()<>=`:", r) })
}

func (g *Guard) homeish(w string) bool {
	if strings.HasPrefix(w, "~") || strings.HasPrefix(w, "$") || strings.HasPrefix(w, "`") || strings.Contains(w, "..") || strings.Contains(w, ".waf") {
		return true
	}
	if home, _ := os.UserHomeDir(); home != "" && strings.HasPrefix(w, foldName(home)) {
		return true
	}
	return slices.ContainsFunc(g.homes, func(h string) bool { return strings.Contains(w, foldName(filepath.Base(h))) })
}

func (g *Guard) movesHome(cmd string) bool {
	for _, m := range cdArg.FindAllStringSubmatch(cmd, -1) {
		if m[1] == "" || m[1] == "-" || g.homeish(m[1]) {
			return true
		}
	}
	return false
}

func namesHome(cmd string) bool {
	home, _ := os.UserHomeDir()
	home = foldName(home)
	return slices.ContainsFunc(wordsOf(cmd), func(w string) bool {
		w = strings.TrimSuffix(w, "/")
		return w == "~" || w == "$home" || home != "" && w == home
	})
}

func (g *Guard) resolvesProtected(cmd, cwd string) bool {
	if cwd == "" {
		return false
	}
	cwd = foldName(cwd)
	for _, w := range wordsOf(cmd) {
		if rest, ok := strings.CutPrefix(w, "$pwd"); ok {
			w = cwd + rest
		}
		if strings.HasPrefix(w, "~") || strings.HasPrefix(w, "$") || strings.HasPrefix(w, "-") {
			continue
		}
		if !strings.HasPrefix(w, "/") {
			w = cwd + "/" + w
		}
		w = filepath.Clean(w)
		for _, pr := range g.protected {
			if pathMatches(w, foldName(pr), true) || pathMatches(w, foldName(realPath(pr)), true) {
				return true
			}
		}
		for _, h := range g.homes {
			if pathMatches(w, foldName(h), false) {
				return true
			}
		}
	}
	return false
}

func pathMatches(pattern, target string, below bool) bool {
	ps, ts := strings.Split(pattern, "/"), strings.Split(target, "/")
	if len(ps) < len(ts) || !below && len(ps) != len(ts) {
		return false
	}
	for i, t := range ts {
		if !matchesName(ps[i], t) {
			return false
		}
	}
	return true
}

func (g *Guard) touchesProtected(cmd, cwd string) bool {
	raw := foldName(cmd)
	cmd = posixClass.ReplaceAllString(normalizeCommand(cmd), "?")
	cwd = realPath(cwd)
	moves := g.cfg.Off() && g.movesHome(cmd)
	loose := moves || g.cfg.Off() && namesHome(cmd)
	if g.resolvesProtected(cmd, cwd) {
		return true
	}
	var names []string
	for _, pr := range g.protected {
		name := strings.ToLower(filepath.Base(pr))
		names = append(names, name)
		if mentions(cmd, pr) {
			return true
		}
		if loose && partNamed(cmd, name, true) {
			return true
		}
		if namesProtected(cmd, foldName(filepath.Base(filepath.Dir(pr))), []string{name}, false, loose) {
			return true
		}
	}
	for _, h := range g.homes {
		for _, form := range forms(h) {
			if namesFolder(cmd, form) {
				return true
			}
			if strings.Contains(cmd, form) && slices.ContainsFunc(names, func(n string) bool {
				return partNamed(cmd, n, loose || strings.Contains(n, ".")) || namesAny(cmd, n, loose)
			}) {
				return true
			}
		}
		if namesProtected(cmd, foldName(filepath.Base(h)), names, true, loose) {
			return true
		}
	}
	return g.cfg.Off() && (substitutedHome(raw) || moves && strings.ContainsAny(strings.NewReplacer("${home}", "", "$home", "").Replace(raw), "$`"))
}

func partNamed(cmd, name string, bare bool) bool {
	for _, w := range strings.FieldsFunc(cmd, func(r rune) bool { return strings.ContainsRune(" \t\n;&|()<>=`:", r) }) {
		if !strings.Contains(w, "/") {
			if bare && (w == name || strings.HasPrefix(w, name+".")) {
				return true
			}
			continue
		}
		for _, part := range strings.Split(w, "/") {
			if part == name || strings.HasPrefix(part, name+".") {
				return true
			}
		}
	}
	return false
}

func substitutedHome(cmd string) bool {
	home, _ := os.UserHomeDir()
	home = foldName(home)
	for _, w := range strings.FieldsFunc(cmd, func(r rune) bool { return strings.ContainsRune(" \t\n;&|()<>", r) }) {
		if !strings.ContainsAny(strings.NewReplacer("${home}", "", "$home", "").Replace(w), "$`") {
			continue
		}
		if strings.HasPrefix(w, "~") || strings.Contains(w, "~/") || strings.Contains(w, "$home") || strings.Contains(w, "${home}") || strings.Contains(w, ".waf") || home != "" && strings.Contains(w, home) {
			return true
		}
	}
	return false
}

func namesProtected(cmd, home string, names []string, bare, relative bool) bool {
	var words []string
	for _, w := range strings.FieldsFunc(cmd, func(r rune) bool { return strings.ContainsRune(" \t\n;&|()<>=`:", r) }) {
		words = append(words, w)
		if strings.Contains(w, "..") {
			words = append(words, filepath.Clean(w))
		}
	}
	for _, word := range words {
		if !relative && !strings.HasPrefix(word, "/") && !strings.HasPrefix(word, "~") && !strings.HasPrefix(word, "$") && !strings.Contains(word, "..") {
			continue
		}
		parts := strings.Split(word, "/")
		for i, part := range parts {
			if !matchesName(part, home) {
				continue
			}
			if i == len(parts)-1 || parts[i+1] == "" {
				if bare {
					return true
				}
				continue
			}
			if slices.ContainsFunc(names, func(n string) bool { return matchesName(parts[i+1], n) || strings.HasPrefix(parts[i+1], n) }) {
				return true
			}
		}
	}
	return false
}

func namesAny(cmd, name string, loose bool) bool {
	for _, w := range wordsOf(cmd) {
		parts := strings.Split(w, "/")
		for i, part := range parts {
			after := i > 0 && (parts[i-1] == ".." || loose && (parts[i-1] == "" || parts[i-1] == "." || strings.Contains(parts[i-1], "$")))
			if strings.ContainsAny(part, "*?[{") && (len(parts) == 1 || after) && matchesName(part, name) {
				return true
			}
		}
	}
	return false
}

var posixClass = regexp.MustCompile(`\[\[:[a-z]+:\]\]`)

func globPattern(p string) string {
	return strings.ReplaceAll(posixClass.ReplaceAllString(p, "?"), "[!", "[^")
}

func matchesName(part, name string) bool {
	for _, p := range expandBraces(part, 0) {
		if p == name {
			return true
		}
		if strings.ContainsAny(p, "*?[") && (!strings.HasPrefix(name, ".") || strings.HasPrefix(p, ".")) {
			if ok, _ := filepath.Match(globPattern(p), name); ok {
				return true
			}
		}
	}
	return false
}

func expandBraces(s string, depth int) []string {
	open := strings.Index(s, "{")
	if open < 0 || depth > 4 {
		return []string{s}
	}
	end := strings.Index(s[open:], "}")
	if end < 0 {
		return []string{s}
	}
	end += open
	var out []string
	for _, alt := range strings.Split(s[open+1:end], ",") {
		out = append(out, expandBraces(s[:open]+alt+s[end+1:], depth+1)...)
	}
	return out
}

func normalizeCommand(cmd string) string {
	cmd = foldName(cmd)
	cmd = strings.NewReplacer(`"`, "", `'`, "", `\`, "", "${home}", "$home").Replace(cmd)
	for {
		next := strings.ReplaceAll(strings.ReplaceAll(cmd, "/./", "/"), "//", "/")
		if next == cmd {
			return cmd
		}
		cmd = next
	}
}

func forms(p string) []string {
	home, _ := os.UserHomeDir()
	p = strings.ToLower(p)
	out := []string{p}
	if home = strings.ToLower(home); home != "" && strings.HasPrefix(p, home+"/") {
		rest := strings.TrimPrefix(p, home)
		out = append(out, "~"+rest, "$home"+rest)
	}
	return out
}

func mentions(cmd, p string) bool {
	return slices.ContainsFunc(forms(p), func(f string) bool { return strings.Contains(cmd, f) })
}

func namesFolder(cmd, form string) bool {
	for i := strings.Index(cmd, form); i >= 0; {
		rest := strings.TrimPrefix(cmd[i+len(form):], "/")
		if rest == "" || strings.ContainsRune(" \t\n;&|()<>*", rune(rest[0])) {
			return true
		}
		j := strings.Index(cmd[i+1:], form)
		if j < 0 {
			break
		}
		i += 1 + j
	}
	return false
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
		if p == name || (strings.Contains(p, "*") && wildcard(p, name)) {
			return true
		}
	}
	return false
}

func (g *Guard) trusted(key string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return key != "" && slices.Contains(g.trust, key)
}

func (g *Guard) judgeCall(ctx context.Context, call Call, gc Context, note string) Decision {
	if g.cfg.Off() {
		return Decision{Allow: true, By: "rules"}
	}
	if g.judge == nil {
		return Decision{Allow: false, By: "judge", Reason: "no judge is configured, so calls outside the rules are blocked"}
	}
	return g.judge.Decide(ctx, call, gc, note)
}
