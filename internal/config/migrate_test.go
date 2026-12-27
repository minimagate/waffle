package config

import (
	"os"

	"github.com/BurntSushi/toml"
	"strings"
	"testing"
)

const legacyFile = `# my waffle
[tiers]
butter = "go/hy4-flash"   # quick
caramel = "go/deepseek-v4.1-flash"
maple = "go/kimi-k3.2-flash"

[providers.go]
base_url = "https://opencode.ai/inference/go/openai/v1"
key_env = "OPENCODE_API_KEY"

[models."deepseek-v4.1-flash"]
context = 300000

[guard]
judge = "openrouter/typesafe/jev-1.16"
fallback = "caramel"

[compact]
model = "butter"
`

func TestMigrateMovesConfigToSettings(t *testing.T) {
	t.Setenv("WAFFLE_HOME", t.TempDir())
	if err := os.WriteFile(LegacyPath(), []byte(legacyFile), 0o644); err != nil {
		t.Fatal(err)
	}
	msg, err := Migrate()
	if err != nil || msg == "" {
		t.Fatalf("migrate: %q %v", msg, err)
	}
	if NeedsHome() {
		t.Fatal("settings.toml was not written")
	}
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Models["main"] != "go/deepseek-v4.1-flash" || cfg.Models["fast"] != "go/hy4-flash" || cfg.Models["strong"] != "go/kimi-k3.2-flash" {
		t.Errorf("models: %v", cfg.Models)
	}
	if cfg.Guard.JudgeAPI != "decisions" {
		t.Errorf("a 1.x judge is a decision model: %q", cfg.Guard.JudgeAPI)
	}
	if cfg.Guard.Fallback != "main" || cfg.Compact.Model != "fast" {
		t.Errorf("aliases: %q %q", cfg.Guard.Fallback, cfg.Compact.Model)
	}
	if cfg.ModelInfo["deepseek-v4.1-flash"].Context != 300000 {
		t.Errorf("model_info: %v", cfg.ModelInfo)
	}
	if cfg.Providers["go"].SessionHeader != "x-opencode-session" {
		t.Errorf("provider: %+v", cfg.Providers["go"])
	}
	b, _ := os.ReadFile(Path())
	if !strings.Contains(string(b), "# my waffle") || !strings.Contains(string(b), "# quick") {
		t.Errorf("comments lost:\n%s", b)
	}
	if _, err := os.Stat(LegacyPath() + ".1x"); err != nil {
		t.Error("old file not kept")
	}
	if msg, _ := Migrate(); msg != "" {
		t.Error("migrated twice")
	}
}

func TestRepoConfigFromWaffle1StillGuards(t *testing.T) {
	t.Setenv("WAFFLE_HOME", t.TempDir())
	repo := t.TempDir()
	_ = os.MkdirAll(RepoDir(repo), 0o755)
	_ = os.WriteFile(RepoDir(repo)+"/config.toml", []byte("[tiers]\ncaramel = \"x/y\"\n[models.\"y\"]\ncontext = 1\n[guard]\ndeny = [\"bin/deploy*\"]\n"), 0o644)
	cfg, err := Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	if !slicesContains(cfg.Guard.Deny, "bin/deploy*") || cfg.Models["main"] != "" {
		t.Errorf("deny %v models %v", cfg.Guard.Deny, cfg.Models)
	}
	if len(cfg.Warnings) == 0 {
		t.Error("no warning")
	}
}

func slicesContains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func TestMigrateTextEdgeCases(t *testing.T) {
	in := "[tiers]\n\"caramel\" = \"go/a\"\n'butter' = \"go/butter\"\n\n[models]\n\"a\" = { context = 5 }\n\n[guard]\nfallback = 'caramel'\n\n[mcp.x]\nenv = { TEAM = \"maple\" }\n"
	out := MigrateText(in)
	var c rawConfig
	if _, err := toml.Decode(out, &c); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if c.Models["main"] != "go/a" || c.Models["fast"] != "go/butter" || c.ModelInfo["a"].Context != 5 {
		t.Errorf("models %v info %v\n%s", c.Models, c.ModelInfo, out)
	}
	if c.Guard.Fallback == nil || *c.Guard.Fallback != "main" || c.MCP["x"].Env["TEAM"] != "maple" {
		t.Errorf("values rewritten wrongly:\n%s", out)
	}
}
