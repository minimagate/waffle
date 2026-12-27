package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/minimagate/waffle/internal/auth"
	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/guard"
	"github.com/minimagate/waffle/internal/knowledge"
	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/turn"
)

var stdin = bufio.NewReader(os.Stdin)

func ask(q string) string {
	fmt.Fprint(os.Stderr, q)
	s, _ := stdin.ReadString('\n')
	return strings.TrimSpace(s)
}

func askSecret(q string) string {
	fmt.Fprint(os.Stderr, q)
	if term.IsTerminal(os.Stdin.Fd()) {
		b, _ := term.ReadPassword(os.Stdin.Fd())
		fmt.Fprintln(os.Stderr)
		return strings.TrimSpace(string(b))
	}
	s, _ := stdin.ReadString('\n')
	return strings.TrimSpace(s)
}

func say(s string) { fmt.Fprintln(os.Stderr, s) }

func loadConfig() (config.Config, knowledge.Repo, error) {
	cwd, _ := os.Getwd()
	repo := knowledge.DetectRepo(cwd)
	cfg, err := config.Load(repo.Checkout())
	return cfg, repo, err
}

func login(args []string) int {
	if err := ensureHome(); err != nil {
		say("waffle: " + err.Error())
		return 2
	}
	cfg, _, err := loadConfig()
	if err != nil {
		say("waffle: " + err.Error())
		return 2
	}
	name := ""
	for _, a := range args {
		if a != "--key" {
			name = strings.ToLower(a)
			break
		}
	}
	if name == "" {
		var names []string
		for n := range cfg.Providers {
			names = append(names, n)
		}
		slices.Sort(names)
		names = append(names, config.SearchProviders...)
		say("Log in to a model provider or a search service:")
		for i, n := range names {
			say(fmt.Sprintf("  %2d. %s%s", i+1, n, loginState(cfg, n)))
		}
		pick := ask("Which one? ")
		if i, err := strconv.Atoi(pick); err == nil && i >= 1 && i <= len(names) {
			name = names[i-1]
		} else {
			name = strings.ToLower(pick)
		}
		if name == "" {
			return 2
		}
	}
	if slices.Contains(config.SearchProviders, name) {
		key := askSecret("API key for " + name + " (input hidden): ")
		if key == "" {
			say("waffle: no key given")
			return 2
		}
		if err := config.StoreKey("web:"+name, key); err != nil {
			say("waffle: " + err.Error())
			return 1
		}
		say("Saved. Web search now runs on " + name + " unless [web] provider names another.")
		return 0
	}
	p, ok := cfg.Providers[name]
	if !ok {
		say(fmt.Sprintf("waffle: no provider %q; add [providers.%s] to %s, or pick one of: %s", name, name, shortHome(config.Path()), strings.Join(config.Presets(), ", ")))
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	existing := ""
	if config.StoredKey("provider:"+name) == "" && (p.KeyEnv != "" || p.KeyCmd != "") {
		if k, err := config.Key("", p.KeyEnv, p.KeyCmd); err == nil && k != "" {
			existing = p.KeyEnv
			if p.KeyCmd != "" && os.Getenv(p.KeyEnv) == "" {
				existing = "key_cmd"
			}
		}
	}
	var key string
	switch {
	case existing != "" && !slices.Contains(args, "--key"):
		say("Using the key from " + existing + "; waffle login " + name + " --key stores another.")
	case name == "openrouter" && !slices.Contains(args, "--key"):
		key, err = auth.OpenRouter(ctx, say)
		if err != nil {
			say("waffle: " + err.Error())
			return 1
		}
	case p.KeyEnv == "" && p.KeyCmd == "":
		say(name + " needs no key.")
	default:
		key = askSecret("API key for " + name + " (input hidden): ")
		if key == "" {
			say("waffle: no key given")
			return 2
		}
	}
	if key != "" {
		if err := config.StoreKey("provider:"+name, key); err != nil {
			say("waffle: " + err.Error())
			return 1
		}
		say("Saved the key for " + name + " in " + shortHome(config.CredentialsPath()) + ".")
	}
	return chooseModels(ctx, name)
}

func loginState(cfg config.Config, name string) string {
	if slices.Contains(config.SearchProviders, name) {
		if config.StoredKey("web:"+name) != "" {
			return "  (logged in)"
		}
		return ""
	}
	p := cfg.Providers[name]
	switch {
	case config.StoredKey("provider:"+name) != "":
		return "  (logged in)"
	case p.KeyEnv != "" && os.Getenv(p.KeyEnv) != "":
		return "  (" + p.KeyEnv + " is set)"
	}
	return ""
}

func chooseModels(ctx context.Context, provider string) int {
	cfg, _, err := loadConfig()
	if err != nil {
		say("waffle: " + err.Error())
		return 2
	}
	reg := model.NewRegistry(cfg)
	if _, _, err := reg.Slug(config.MainModel); err == nil {
		if a := ask("Use " + provider + " for the main and fast models too? [y/N] "); !strings.HasPrefix(strings.ToLower(a), "y") {
			return 0
		}
	}
	mainID, fastID, preset := config.PresetModels(provider)
	ids := reg.ModelIDs(ctx, provider)
	pickModel := func(role, suggest string) string {
		if len(ids) > 0 && len(ids) <= 60 {
			for i, id := range ids {
				say(fmt.Sprintf("  %2d. %s", i+1, id))
			}
		} else if len(ids) > 60 {
			say(fmt.Sprintf("%s serves %d models; type an id, such as %s.", provider, len(ids), ids[0]))
		}
		q := "Model for " + role
		if suggest != "" {
			q += " [" + suggest + "]"
		}
		a := ask(q + ": ")
		if i, err := strconv.Atoi(a); err == nil && i >= 1 && i <= len(ids) {
			return ids[i-1]
		}
		if a == "" {
			return suggest
		}
		return a
	}
	if !preset {
		mainID, fastID = "", ""
	}
	main := pickModel("main, the one that works", mainID)
	if main == "" {
		say("No model set; set models.main in " + shortHome(config.Path()) + " when you are ready.")
		return 0
	}
	fast := pickModel("fast, for titles, recaps, compaction and the guard (empty uses main)", fastID)
	if err := config.SetModel(config.MainModel, provider+"/"+main); err != nil {
		say("waffle: " + err.Error())
		return 1
	}
	if fast != "" {
		err = config.SetModel(config.FastModel, provider+"/"+fast)
	} else {
		err = config.UnsetModel(config.FastModel)
	}
	if err != nil {
		say("waffle: " + err.Error())
		return 1
	}
	say("Set in " + shortHome(config.Path()) + ". Run waffle to start.")
	return 0
}

func logout(args []string) int {
	if len(args) == 0 {
		say("waffle: logout takes a provider or search service, such as waffle logout anthropic")
		return 2
	}
	name := strings.ToLower(args[0])
	kind := "provider:"
	if slices.Contains(config.SearchProviders, name) {
		kind = "web:"
	}
	if config.StoredKey(kind+name) == "" {
		say("waffle: no stored key for " + name)
		return 1
	}
	if err := config.StoreKey(kind+name, ""); err != nil {
		say("waffle: " + err.Error())
		return 1
	}
	say("Removed the key for " + name + ".")
	return 0
}

func mcpCommand(args []string) int {
	cfg, repo, err := loadConfig()
	if err != nil {
		say("waffle: " + err.Error())
		return 2
	}
	verb, name := "list", ""
	if len(args) > 0 {
		verb = args[0]
	}
	if len(args) > 1 {
		name = args[1]
	}
	if verb == "list" {
		if len(cfg.MCP) == 0 {
			say("No MCP servers. Add them under [mcp.<name>] in " + shortHome(config.Path()) + " or in " + shortHome(config.MCPPath()) + ".")
			return 0
		}
		var names []string
		for n := range cfg.MCP {
			names = append(names, n)
		}
		slices.Sort(names)
		for _, n := range names {
			c := cfg.MCP[n]
			what := c.URL
			if what == "" {
				what = strings.Join(c.Command, " ")
			}
			state := ""
			c.URL, _ = config.ExpandVars(c.URL)
			if _, ok := auth.Stored(n, c.URL); ok {
				state = "  (logged in)"
			}
			say(fmt.Sprintf("%s  %s  [%s]%s", n, what, c.Origin, state))
		}
		return 0
	}
	c, ok := cfg.MCP[name]
	if !ok {
		say(fmt.Sprintf("waffle: no MCP server %q", name))
		return 2
	}
	switch verb {
	case "login":
		if c.Origin == "repo" && !guard.New(cfg.Guard, repo.TrustName(), nil).Trusted(turn.MCPTrustKey(repo, name, c)) {
			say(fmt.Sprintf("waffle: %s comes from this repository's .mcp.json: run /mcp enable %s in waffle first", name, name))
			return 2
		}
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
		defer cancel()
		if _, err := auth.LoginMCP(ctx, name, c, say); err != nil {
			say("waffle: " + err.Error())
			return 1
		}
		say("Logged in to " + name + ".")
		return 0
	case "logout":
		if err := config.StoreMCP(name, nil); err != nil {
			say("waffle: " + err.Error())
			return 1
		}
		say("Logged out of " + name + ".")
		return 0
	}
	say("waffle: mcp takes list, login or logout")
	return 2
}

var errNoSubcommand = errors.New("no subcommand")

func subcommand(args []string) (int, error) {
	if len(args) == 0 {
		return 0, errNoSubcommand
	}
	switch args[0] {
	case "login", "logout", "mcp":
		if msg, err := config.Migrate(); err != nil {
			say("waffle: " + err.Error())
		} else if msg != "" {
			say("waffle: " + msg)
		}
	}
	rest := args[1:]
	switch args[0] {
	case "login":
		names := slices.DeleteFunc(slices.Clone(rest), func(a string) bool { return a == "--key" })
		if len(rest) > 2 || len(names) > 1 || len(names) == 1 && !knownLogin(names[0]) {
			return 0, errNoSubcommand
		}
		return login(rest), nil
	case "logout":
		if len(rest) != 1 || !knownLogin(rest[0]) {
			return 0, errNoSubcommand
		}
		return logout(rest), nil
	case "mcp":
		if len(rest) == 1 && rest[0] == "list" || len(rest) == 2 && (rest[0] == "login" || rest[0] == "logout") {
			return mcpCommand(rest), nil
		}
	}
	return 0, errNoSubcommand
}

func knownLogin(name string) bool {
	name = strings.ToLower(name)
	if slices.Contains(config.SearchProviders, name) || config.IsPreset(name) {
		return true
	}
	cfg, _, err := loadConfig()
	_, ok := cfg.Providers[name]
	return err == nil && ok
}
