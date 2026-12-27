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
)

type Provider struct {
	BaseURL string `toml:"base_url"`
	KeyEnv  string `toml:"key_env"`
	KeyCmd  string `toml:"key_cmd"`
}

type ModelOverride struct {
	ReasoningEffort string   `toml:"reasoning_effort"`
	Context         int      `toml:"context"`
	Vision          *bool    `toml:"vision"`
	PriceIn         *float64 `toml:"price_in"`
	PriceOut        *float64 `toml:"price_out"`
}

type Guard struct {
	Judge       string   `toml:"judge"`
	Fallback    string   `toml:"fallback"`
	Allow       []string `toml:"allow"`
	Deny        []string `toml:"deny"`
	Environment []string `toml:"environment"`
	Block       []string `toml:"block"`
	AllowRules  []string `toml:"allow_rules"`
}

type Compact struct {
	Model     string `toml:"model"`
	Threshold int    `toml:"threshold"`
}

type Web struct {
	Search string `toml:"search"`
	KeyEnv string `toml:"key_env"`
	KeyCmd string `toml:"key_cmd"`
}

type UI struct {
	Thinking *int `toml:"thinking"`
	Recap    *int `toml:"recap"`
}

type MCP struct {
	Command []string          `toml:"command"`
	Env     map[string]string `toml:"env"`
	URL     string            `toml:"url"`
	Headers map[string]string `toml:"headers"`
	KeyEnv  string            `toml:"key_env"`
	KeyCmd  string            `toml:"key_cmd"`
	Tools   []string          `toml:"tools"`
	Read    []string          `toml:"read"`
}

type Config struct {
	Agents    string                   `toml:"agents"`
	Tiers     map[string]string        `toml:"tiers"`
	Providers map[string]Provider      `toml:"providers"`
	Models    map[string]ModelOverride `toml:"models"`
	Guard     Guard                    `toml:"guard"`
	Compact   Compact                  `toml:"compact"`
	Web       Web                      `toml:"web"`
	UI        UI                       `toml:"ui"`
	MCP       map[string]MCP           `toml:"mcp"`

	Warnings []string `toml:"-"`
}

const (
	DefaultTier = "caramel"
	HelperTier  = "butter"
)

func Default() Config {
	return Config{
		Agents: "~/.agents",
		Tiers: map[string]string{
			"butter":  "go/hy4-flash",
			"caramel": "go/deepseek-v4.1-flash",
			"maple":   "go/kimi-k3.2-flash",
		},
		Providers: map[string]Provider{
			"openrouter": {BaseURL: "https://openrouter.ai/api/v1", KeyEnv: "OPENROUTER_API_KEY"},
			"go": {
				BaseURL: "https://opencode.ai/inference/go/openai/v1",
				KeyEnv:  "OPENCODE_API_KEY",
				KeyCmd:  "security find-generic-password -s opencode-go -w",
			},
		},
		Models: map[string]ModelOverride{},
		Guard: Guard{
			Judge:    "openrouter/typesafe/jev-1.14",
			Fallback: DefaultTier,
			Deny:     []string{"rm -rf /*", "rm -rf ~*", "rm -rf $HOME*", "git push --force*", "git push -f*", "sudo *"},
		},
		Compact: Compact{Model: HelperTier, Threshold: 400000},
		Web:     Web{Search: "parallel", KeyEnv: "PARALLEL_API_KEY"},
		UI:      UI{Thinking: ptr(2), Recap: ptr(5)},
		MCP:     map[string]MCP{},
	}
}

func ptr[T any](v T) *T { return &v }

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

func GlobalPath() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "waffle", "config.toml")
	}
	return filepath.Join(Home(), ".config", "waffle", "config.toml")
}

func RepoPath(repoRoot string) string {
	return filepath.Join(repoRoot, ".agents", "waffle.toml")
}

func DataDir() string {
	if x := os.Getenv("WAFFLE_DATA"); x != "" {
		return x
	}
	if x := os.Getenv("XDG_DATA_HOME"); x != "" {
		return filepath.Join(x, "waffle")
	}
	return filepath.Join(Home(), ".local", "share", "waffle")
}

func CacheDir() string {
	if x := os.Getenv("XDG_CACHE_HOME"); x != "" {
		return filepath.Join(x, "waffle")
	}
	return filepath.Join(Home(), ".cache", "waffle")
}

type rawGuard struct {
	Judge       *string  `toml:"judge"`
	Fallback    *string  `toml:"fallback"`
	Allow       []string `toml:"allow"`
	Deny        []string `toml:"deny"`
	Environment []string `toml:"environment"`
	Block       []string `toml:"block"`
	AllowRules  []string `toml:"allow_rules"`
}

type rawConfig struct {
	Agents    string                   `toml:"agents"`
	Tiers     map[string]string        `toml:"tiers"`
	Providers map[string]Provider      `toml:"providers"`
	Models    map[string]ModelOverride `toml:"models"`
	Guard     rawGuard                 `toml:"guard"`
	Compact   Compact                  `toml:"compact"`
	Web       Web                      `toml:"web"`
	UI        UI                       `toml:"ui"`
	MCP       map[string]MCP           `toml:"mcp"`
}

func Load(repoRoot string) (Config, error) {
	cfg := Default()
	var global rawConfig
	if md, err := toml.DecodeFile(GlobalPath(), &global); err != nil && !errors.Is(err, os.ErrNotExist) {
		return cfg, fmt.Errorf("%s: %w", GlobalPath(), err)
	} else if err == nil {
		mergeGlobal(&cfg, global)
		told := map[string]bool{}
		for _, k := range md.Undecoded() {
			top := k[0]
			switch {
			case told[top]:
			case moved[top] != "":
				told[top] = true
				cfg.Warnings = append(cfg.Warnings, "config: "+top+" ignored; "+moved[top])
			default:
				cfg.Warnings = append(cfg.Warnings, fmt.Sprintf("config: unknown key %q ignored", k.String()))
			}
		}
	}
	if repoRoot != "" {
		path := RepoPath(repoRoot)
		var repo Config
		md, err := toml.DecodeFile(path, &repo)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return cfg, fmt.Errorf("%s: %w", path, err)
		}
		if err == nil {
			mergeRepo(&cfg, repo, md)
		}
	}
	return cfg, nil
}

var moved = map[string]string{
	"skills": "the folder is now set with agents, ~/.agents by default",
	"hooks":  "hooks now live in hooks.json in the agents folder, in the standard format",
}

func mergeGlobal(cfg *Config, g rawConfig) {
	if g.Agents != "" {
		cfg.Agents = g.Agents
	}
	for k, v := range g.Tiers {
		cfg.Tiers[k] = v
	}
	for k, v := range g.Providers {
		base := cfg.Providers[k]
		if v.BaseURL != "" {
			base.BaseURL = v.BaseURL
		}
		if v.KeyEnv != "" || v.KeyCmd != "" {
			base.KeyEnv, base.KeyCmd = v.KeyEnv, v.KeyCmd
		}
		cfg.Providers[k] = base
	}
	for k, v := range g.Models {
		cfg.Models[k] = v
	}
	if g.Guard.Judge != nil {
		cfg.Guard.Judge = *g.Guard.Judge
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
	if g.Web.Search != "" {
		cfg.Web.Search = g.Web.Search
	}
	if g.Web.KeyEnv != "" || g.Web.KeyCmd != "" {
		cfg.Web.KeyEnv, cfg.Web.KeyCmd = g.Web.KeyEnv, g.Web.KeyCmd
	}
	if g.UI.Thinking != nil {
		cfg.UI.Thinking = g.UI.Thinking
	}
	if g.UI.Recap != nil {
		cfg.UI.Recap = g.UI.Recap
	}
	for k, v := range g.MCP {
		cfg.MCP[k] = v
	}
}

func mergeRepo(cfg *Config, r Config, md toml.MetaData) {
	cfg.Guard.Deny = append(cfg.Guard.Deny, r.Guard.Deny...)
	cfg.Guard.Block = append(cfg.Guard.Block, r.Guard.Block...)
	for _, k := range md.Keys() {
		key := k.String()
		if key == "guard" || key == "guard.deny" || key == "guard.block" {
			continue
		}
		cfg.Warnings = append(cfg.Warnings, fmt.Sprintf("repo config: %q ignored; a repo can only add guard.deny and guard.block", key))
	}
}

func Key(envName, cmd string) (string, error) {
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
	switch {
	case envName != "" && cmd != "":
		return "", fmt.Errorf("no key: set %s or key_cmd", envName)
	case envName != "":
		return "", fmt.Errorf("no key: set %s", envName)
	case cmdErr != nil:
		return "", fmt.Errorf("no key: key_cmd failed: %w", cmdErr)
	default:
		return "", errors.New("no key: key_cmd returned nothing")
	}
}
