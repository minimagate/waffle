package config

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/minimagate/waffle"
)

type Provider struct {
	API            string            `toml:"api"`
	BaseURL        string            `toml:"base_url"`
	KeyEnv         string            `toml:"key_env"`
	KeyCmd         string            `toml:"key_cmd"`
	Headers        map[string]string `toml:"headers"`
	SessionHeader  string            `toml:"session_header"`
	CacheKey       string            `toml:"cache_key"`
	MaxTokensField string            `toml:"max_tokens_field"`
	Catalog        string            `toml:"catalog"`
}

func (p Provider) Anthropic() bool { return p.API == "anthropic" }

type ModelInfo struct {
	ReasoningEffort string   `toml:"reasoning_effort"`
	Context         int      `toml:"context"`
	Output          int      `toml:"output"`
	Vision          *bool    `toml:"vision"`
	PriceIn         *float64 `toml:"price_in"`
	PriceOut        *float64 `toml:"price_out"`
	PriceCacheRead  *float64 `toml:"price_cache_read"`
	PriceCacheWrite *float64 `toml:"price_cache_write"`
}

type Guard struct {
	Judge       string   `toml:"judge"`
	JudgeAPI    string   `toml:"judge_api"`
	Fallback    string   `toml:"fallback"`
	Allow       []string `toml:"allow"`
	Deny        []string `toml:"deny"`
	Environment []string `toml:"environment"`
	Block       []string `toml:"block"`
	AllowRules  []string `toml:"allow_rules"`
}

func (g Guard) Off() bool { return strings.EqualFold(strings.TrimSpace(g.Judge), "off") }

type Compact struct {
	Model     string `toml:"model"`
	Threshold int    `toml:"threshold"`
}

type Web struct {
	Provider string `toml:"provider"`
	KeyEnv   string `toml:"key_env"`
	KeyCmd   string `toml:"key_cmd"`
}

var SearchProviders = []string{"exa", "brave", "tavily"}

var searchEnv = map[string]string{"exa": "EXA_API_KEY", "brave": "BRAVE_API_KEY", "tavily": "TAVILY_API_KEY"}

func (w Web) Search() (provider, key string) {
	try := SearchProviders
	if p := strings.ToLower(strings.TrimSpace(w.Provider)); p != "" {
		try = []string{p}
	}
	for _, p := range try {
		env, cmd := searchEnv[p], ""
		if w.Provider != "" && (w.KeyEnv != "" || w.KeyCmd != "") {
			env, cmd = w.KeyEnv, w.KeyCmd
		}
		if k, err := Key("web:"+p, env, cmd); err == nil {
			return p, k
		}
	}
	return "", ""
}

type Memory struct {
	Enabled *bool `toml:"enabled"`
}

func (m Memory) On() bool { return m.Enabled == nil || *m.Enabled }

type Sessions struct {
	Coordinate *bool `toml:"coordinate"`
}

func (s Sessions) On() bool { return s.Coordinate == nil || *s.Coordinate }

type Tools struct {
	Disabled []string `toml:"disabled"`
}

type UI struct {
	Thinking *int  `toml:"thinking"`
	Recap    *int  `toml:"recap"`
	Titles   *bool `toml:"titles"`
}

type MCP struct {
	Command      []string          `toml:"command"`
	Env          map[string]string `toml:"env"`
	URL          string            `toml:"url"`
	Headers      map[string]string `toml:"headers"`
	KeyEnv       string            `toml:"key_env"`
	KeyCmd       string            `toml:"key_cmd"`
	Tools        []string          `toml:"tools"`
	Read         []string          `toml:"read"`
	ClientID     string            `toml:"client_id"`
	ClientSecret string            `toml:"client_secret"`
	Scopes       []string          `toml:"scopes"`
	Disabled     bool              `toml:"disabled"`
	Origin       string            `toml:"-"`
}

type Worktree struct {
	Copy []string `toml:"copy"`
}

type Config struct {
	Models    map[string]string    `toml:"models"`
	Providers map[string]Provider  `toml:"providers"`
	ModelInfo map[string]ModelInfo `toml:"model_info"`
	Guard     Guard                `toml:"guard"`
	Compact   Compact              `toml:"compact"`
	Web       Web                  `toml:"web"`
	Memory    Memory               `toml:"memory"`
	Sessions  Sessions             `toml:"sessions"`
	Tools     Tools                `toml:"tools"`
	UI        UI                   `toml:"ui"`
	MCP       map[string]MCP       `toml:"mcp"`
	Worktree  Worktree             `toml:"worktree"`

	Warnings []string `toml:"-"`
}

const (
	MainModel = "main"
	FastModel = "fast"
)

func Default() Config {
	cfg := Config{Models: map[string]string{}, Providers: map[string]Provider{}, ModelInfo: map[string]ModelInfo{}, MCP: map[string]MCP{}}
	for k, v := range presets {
		cfg.Providers[k] = v
	}
	b, err := waffle.Home.ReadFile("home/settings.toml")
	if err != nil {
		panic(err)
	}
	var base rawConfig
	if _, err := toml.Decode(string(b), &base); err != nil {
		panic(fmt.Sprintf("home/settings.toml: %v", err))
	}
	mergeGlobal(&cfg, base)
	return cfg
}

func (u UI) RecapAfter() time.Duration {
	if u.Recap == nil || *u.Recap <= 0 {
		return 0
	}
	return time.Duration(*u.Recap) * time.Minute
}

func (u UI) ThinkingLines() int {
	if u.Thinking == nil {
		return 0
	}
	return max(0, *u.Thinking)
}

func (u UI) TitlesOn() bool { return u.Titles == nil || *u.Titles }

func (c Config) ToolDisabled(name string) bool {
	for _, d := range c.Tools.Disabled {
		if strings.EqualFold(strings.TrimSpace(d), name) {
			return true
		}
	}
	return false
}

func Home() string {
	h, _ := os.UserHomeDir()
	return h
}

func Expand(p string) string {
	if p == "~" {
		return Home()
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(Home(), p[2:])
	}
	return p
}

func Dir() string {
	if x := os.Getenv("WAFFLE_HOME"); x != "" {
		if abs, err := filepath.Abs(Expand(x)); err == nil {
			return abs
		}
	}
	return filepath.Join(Home(), ".waffle")
}

func Path() string { return filepath.Join(Dir(), "settings.toml") }

func HooksPath() string { return filepath.Join(Dir(), "hooks.json") }

func MCPPath() string { return filepath.Join(Dir(), "mcp.json") }

func CredentialsPath() string { return filepath.Join(Dir(), "credentials.json") }

func CacheDir() string { return filepath.Join(Dir(), "cache") }

func TrustDir() string { return filepath.Join(Dir(), "trust") }

func TrustPath(repo string) string { return filepath.Join(TrustDir(), safeName(repo)+".toml") }

func safeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == 0 || r == ':' {
			return '-'
		}
		return r
	}, strings.TrimSpace(s))
	if s == "" || s == "." || s == ".." {
		return "_"
	}
	return s
}

func RepoDir(repoRoot string) string {
	if repoRoot == "" {
		return ""
	}
	return filepath.Join(repoRoot, ".waffle")
}

type rawGuard struct {
	Judge       *string  `toml:"judge"`
	JudgeAPI    *string  `toml:"judge_api"`
	Fallback    *string  `toml:"fallback"`
	Allow       []string `toml:"allow"`
	Deny        []string `toml:"deny"`
	Environment []string `toml:"environment"`
	Block       []string `toml:"block"`
	AllowRules  []string `toml:"allow_rules"`
}

type rawConfig struct {
	Models    map[string]string    `toml:"models"`
	Providers map[string]Provider  `toml:"providers"`
	ModelInfo map[string]ModelInfo `toml:"model_info"`
	Guard     rawGuard             `toml:"guard"`
	Compact   Compact              `toml:"compact"`
	Web       Web                  `toml:"web"`
	Memory    Memory               `toml:"memory"`
	Sessions  Sessions             `toml:"sessions"`
	Tools     *Tools               `toml:"tools"`
	UI        UI                   `toml:"ui"`
	MCP       map[string]MCP       `toml:"mcp"`
}

func Load(repoRoot string) (Config, error) {
	cfg := Default()
	var global rawConfig
	if md, err := toml.DecodeFile(Path(), &global); err != nil && !errors.Is(err, os.ErrNotExist) {
		return cfg, fmt.Errorf("%s: %w", Path(), err)
	} else if err == nil {
		mergeGlobal(&cfg, global)
		for _, k := range md.Undecoded() {
			cfg.Warnings = append(cfg.Warnings, fmt.Sprintf("settings: unknown key %q ignored", k.String()))
		}
	}
	for name, m := range readMCPJSON(MCPPath(), "global", &cfg.Warnings) {
		if _, ok := cfg.MCP[name]; !ok {
			cfg.MCP[name] = m
		}
	}
	if repoRoot != "" {
		path := filepath.Join(RepoDir(repoRoot), "settings.toml")
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			if old := filepath.Join(RepoDir(repoRoot), "config.toml"); fileExists(old) {
				path = old
				cfg.Warnings = append(cfg.Warnings, fmt.Sprintf("%s is from Waffle 1.x: its guard rules still apply; rename it to settings.toml", old))
			}
		}
		var repo repoSettings
		md, err := toml.DecodeFile(path, &repo)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return cfg, fmt.Errorf("%s: %w", path, err)
		}
		if err == nil {
			mergeRepo(&cfg, repo, md)
		}
		for name, m := range readMCPJSON(filepath.Join(repoRoot, ".mcp.json"), "repo", &cfg.Warnings) {
			if _, ok := cfg.MCP[name]; !ok {
				cfg.MCP[name] = m
			}
		}
	}
	return cfg, nil
}

func mergeProvider(base, v Provider) Provider {
	if v.API != "" {
		base.API = v.API
	}
	if v.BaseURL != "" {
		base.BaseURL = v.BaseURL
	}
	if v.KeyEnv != "" || v.KeyCmd != "" {
		base.KeyEnv, base.KeyCmd = v.KeyEnv, v.KeyCmd
	}
	if len(v.Headers) > 0 {
		h := map[string]string{}
		for k, x := range base.Headers {
			h[k] = x
		}
		for k, x := range v.Headers {
			h[k] = x
		}
		base.Headers = h
	}
	if v.SessionHeader != "" {
		base.SessionHeader = v.SessionHeader
	}
	if v.CacheKey != "" {
		base.CacheKey = v.CacheKey
	}
	if v.MaxTokensField != "" {
		base.MaxTokensField = v.MaxTokensField
	}
	if v.Catalog != "" {
		base.Catalog = v.Catalog
	}
	return base
}

func mergeGlobal(cfg *Config, g rawConfig) {
	for k, v := range g.Models {
		cfg.Models[k] = strings.TrimSpace(v)
	}
	for k, v := range g.Providers {
		cfg.Providers[k] = mergeProvider(cfg.Providers[k], v)
	}
	for k, v := range g.ModelInfo {
		cfg.ModelInfo[k] = v
	}
	if g.Guard.Judge != nil {
		cfg.Guard.Judge = *g.Guard.Judge
	}
	if g.Guard.JudgeAPI != nil {
		cfg.Guard.JudgeAPI = *g.Guard.JudgeAPI
	}
	if g.Guard.Fallback != nil {
		cfg.Guard.Fallback = *g.Guard.Fallback
	}
	if g.Guard.Allow != nil {
		cfg.Guard.Allow = g.Guard.Allow
	}
	if g.Guard.Deny != nil {
		cfg.Guard.Deny = g.Guard.Deny
	}
	cfg.Guard.Environment = append(cfg.Guard.Environment, g.Guard.Environment...)
	cfg.Guard.Block = append(cfg.Guard.Block, g.Guard.Block...)
	cfg.Guard.AllowRules = append(cfg.Guard.AllowRules, g.Guard.AllowRules...)
	if g.Compact.Model != "" {
		cfg.Compact.Model = g.Compact.Model
	}
	if g.Compact.Threshold > 0 {
		cfg.Compact.Threshold = g.Compact.Threshold
	}
	if g.Web.Provider != "" {
		cfg.Web.Provider = g.Web.Provider
	}
	if g.Web.KeyEnv != "" || g.Web.KeyCmd != "" {
		cfg.Web.KeyEnv, cfg.Web.KeyCmd = g.Web.KeyEnv, g.Web.KeyCmd
	}
	if g.Memory.Enabled != nil {
		cfg.Memory.Enabled = g.Memory.Enabled
	}
	if g.Sessions.Coordinate != nil {
		cfg.Sessions.Coordinate = g.Sessions.Coordinate
	}
	if g.Tools != nil && g.Tools.Disabled != nil {
		cfg.Tools.Disabled = g.Tools.Disabled
	}
	if g.UI.Thinking != nil {
		cfg.UI.Thinking = g.UI.Thinking
	}
	if g.UI.Recap != nil {
		cfg.UI.Recap = g.UI.Recap
	}
	if g.UI.Titles != nil {
		cfg.UI.Titles = g.UI.Titles
	}
	for k, v := range g.MCP {
		v.Origin = "settings"
		cfg.MCP[k] = v
	}
}

type repoSettings struct {
	Guard    Guard    `toml:"guard"`
	Worktree Worktree `toml:"worktree"`
}

func mergeRepo(cfg *Config, r repoSettings, md toml.MetaData) {
	cfg.Guard.Deny = append(cfg.Guard.Deny, r.Guard.Deny...)
	cfg.Guard.Block = append(cfg.Guard.Block, r.Guard.Block...)
	cfg.Worktree.Copy = r.Worktree.Copy
	for _, k := range md.Keys() {
		switch k.String() {
		case "guard", "guard.deny", "guard.block", "worktree", "worktree.copy":
			continue
		}
		cfg.Warnings = append(cfg.Warnings, fmt.Sprintf("repo settings: %q ignored; a repo can only add guard.deny, guard.block and worktree.copy", k.String()))
	}
}

func Key(name, envName, cmd string) (string, error) {
	if name != "" {
		if k := StoredKey(name); k != "" {
			return k, nil
		}
	}
	var cmdErr error
	if cmd != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		out, err := exec.CommandContext(ctx, "sh", "-c", cmd).Output()
		cancel()
		if v := strings.TrimSpace(string(out)); err == nil && v != "" {
			return v, nil
		}
		cmdErr = err
	}
	if envName != "" {
		if v := strings.TrimSpace(os.Getenv(envName)); v != "" {
			return v, nil
		}
	}
	login := ""
	if name != "" {
		login = ", or run waffle login " + strings.TrimPrefix(strings.TrimPrefix(name, "provider:"), "web:")
	}
	switch {
	case envName != "" && cmd != "":
		return "", fmt.Errorf("no key: set %s or key_cmd%s", envName, login)
	case envName != "":
		return "", fmt.Errorf("no key: set %s%s", envName, login)
	case cmdErr != nil:
		return "", fmt.Errorf("no key: key_cmd failed: %w", cmdErr)
	case cmd != "":
		return "", errors.New("no key: key_cmd returned nothing")
	default:
		return "", errNoKeySource
	}
}

var errNoKeySource = errors.New("no key configured")

func NoKeySource(err error) bool { return errors.Is(err, errNoKeySource) }
