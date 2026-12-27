package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadMergesAndWarns(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("WAFFLE_HOME", "")
	if Dir() != filepath.Join(home, ".waffle") || Path() != filepath.Join(home, ".waffle", "settings.toml") || HooksPath() != filepath.Join(home, ".waffle", "hooks.json") {
		t.Fatalf("paths %s %s %s", Dir(), Path(), HooksPath())
	}

	t.Setenv("WAFFLE_HOME", "~/w")
	if Dir() != filepath.Join(home, "w") {
		t.Fatalf("WAFFLE_HOME ~/w gave %s", Dir())
	}
	t.Setenv("WAFFLE_HOME", "")

	gpath := Path()
	if err := os.MkdirAll(filepath.Dir(gpath), 0o755); err != nil {
		t.Fatal(err)
	}
	globalTOML := `
unknown_top = "oops"
[models]
main = "openrouter/custom-main"
[guard]
judge = ""
fallback = ""
block = ["no prod"]
[ui]
thinking = 0
recap = 0
`
	if err := os.WriteFile(gpath, []byte(globalTOML), 0o644); err != nil {
		t.Fatal(err)
	}

	repo := filepath.Join(home, "repo")
	rpath := filepath.Join(RepoDir(repo), "settings.toml")
	if err := os.MkdirAll(filepath.Dir(rpath), 0o755); err != nil {
		t.Fatal(err)
	}
	repoTOML := `
[models]
main = "evil/model"
[guard]
allow = ["*"]
deny = ["curl *"]
block = ["no deploy"]
`
	if err := os.WriteFile(rpath, []byte(repoTOML), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Models["main"] != "openrouter/custom-main" {
		t.Fatalf("model %q", cfg.Models["main"])
	}
	if cfg.Guard.Judge != "" || cfg.Guard.Fallback != "" {
		t.Fatalf("judge/fallback not cleared: %q %q", cfg.Guard.Judge, cfg.Guard.Fallback)
	}
	if len(cfg.Guard.Allow) != 0 {
		t.Fatalf("repo changed allow to %v", cfg.Guard.Allow)
	}
	if cfg.UI.ThinkingLines() != 0 || cfg.UI.RecapAfter() != 0 {
		t.Fatalf("ui %+v", cfg.UI)
	}
	joined := strings.Join(cfg.Warnings, "\n")
	for _, want := range []string{"unknown_top", `"models"`, "guard.allow"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing warning for %q in:\n%s", want, joined)
		}
	}
}

func TestExpandAndKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := Expand("~"); got != home {
		t.Fatalf("Expand(~) = %q", got)
	}
	if got := Expand("~/a/b"); got != filepath.Join(home, "a", "b") {
		t.Fatalf("Expand(~/a/b) = %q", got)
	}
	t.Setenv("TEST_WAFFLE_KEY", "secret-val")
	t.Setenv("WAFFLE_HOME", filepath.Join(home, "w"))
	if k, err := Key("", "TEST_WAFFLE_KEY", ""); err != nil || k != "secret-val" {
		t.Fatalf("Key env: %q %v", k, err)
	}
	if _, err := Key("", "", "exit 3"); err == nil || !strings.Contains(err.Error(), "key_cmd failed") {
		t.Fatalf("Key cmd failure: %v", err)
	}
	if _, err := Key("provider:x", "MISSING_WAFFLE_KEY_XYZ", ""); err == nil || !strings.Contains(err.Error(), "MISSING_WAFFLE_KEY_XYZ") || !strings.Contains(err.Error(), "waffle login x") {
		t.Fatalf("Key missing env: %v", err)
	}
	if err := StoreKey("provider:x", "stored"); err != nil {
		t.Fatal(err)
	}
	if k, err := Key("provider:x", "TEST_WAFFLE_KEY", ""); err != nil || k != "stored" {
		t.Fatalf("a stored key wins: %q %v", k, err)
	}
	if st, err := os.Stat(CredentialsPath()); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("credentials mode: %v %v", st, err)
	}
	if _, err := Key("", "", ""); !NoKeySource(err) {
		t.Fatalf("no source: %v", err)
	}
}

func TestPresetsMergeAndMCPJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("WAFFLE_HOME", home)
	if err := os.WriteFile(Path(), []byte("[providers.openai]\nbase_url = \"http://proxy/v1\"\n[providers.mine]\nbase_url = \"http://mine/v1\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(MCPPath(), []byte(`{"mcpServers":{"docs":{"type":"http","url":"https://d/mcp"},"fs":{"command":"fs-mcp","args":["--root","/x"],"env":{"T":"${TOKEN}"}}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(home, "repo")
	_ = os.MkdirAll(repo, 0o755)
	_ = os.WriteFile(filepath.Join(repo, ".mcp.json"), []byte(`{"mcpServers":{"local":{"command":"x"}}}`), 0o644)
	cfg, err := Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	o := cfg.Providers["openai"]
	if o.BaseURL != "http://proxy/v1" || o.KeyEnv != "OPENAI_API_KEY" || o.CacheKey != "prompt_cache_key" {
		t.Fatalf("openai preset not merged: %+v", o)
	}
	if !cfg.Providers["anthropic"].Anthropic() || cfg.Providers["mine"].BaseURL != "http://mine/v1" {
		t.Fatalf("providers %+v", cfg.Providers)
	}
	if d := cfg.MCP["docs"]; d.URL != "https://d/mcp" || d.Origin != "global" {
		t.Fatalf("docs %+v", d)
	}
	if f := cfg.MCP["fs"]; strings.Join(f.Command, " ") != "fs-mcp --root /x" || f.Env["T"] != "${TOKEN}" {
		t.Fatalf("fs %+v", f)
	}
	if l := cfg.MCP["local"]; l.Origin != "repo" {
		t.Fatalf("repo server %+v", l)
	}
	if !cfg.Memory.On() || !cfg.Sessions.On() || !cfg.UI.TitlesOn() || cfg.Guard.Judge != FastModel || cfg.Guard.Off() {
		t.Fatalf("defaults %+v %+v", cfg.Memory, cfg.Guard)
	}
}
