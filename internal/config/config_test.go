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
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("WAFFLE_DATA", "")

	gpath := GlobalPath()
	if err := os.MkdirAll(filepath.Dir(gpath), 0o755); err != nil {
		t.Fatal(err)
	}
	globalTOML := `
unknown_top = "oops"
skills = "~/.waffle"
[tiers]
caramel = "go/custom-caramel"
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
	rpath := RepoPath(repo)
	if err := os.MkdirAll(filepath.Dir(rpath), 0o755); err != nil {
		t.Fatal(err)
	}
	repoTOML := `
agents = "/evil"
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
	if cfg.Tiers["caramel"] != "go/custom-caramel" {
		t.Fatalf("tier %q", cfg.Tiers["caramel"])
	}
	if cfg.Guard.Judge != "" || cfg.Guard.Fallback != "" {
		t.Fatalf("judge/fallback not cleared: %q %q", cfg.Guard.Judge, cfg.Guard.Fallback)
	}
	if cfg.Agents != "~/.agents" {
		t.Fatalf("repo changed agents to %q", cfg.Agents)
	}
	if len(cfg.Guard.Allow) != 0 {
		t.Fatalf("repo changed allow to %v", cfg.Guard.Allow)
	}
	if cfg.UI.ThinkingLines() != 0 || cfg.UI.RecapAfter() != 0 {
		t.Fatalf("ui %+v", cfg.UI)
	}
	joined := strings.Join(cfg.Warnings, "\n")
	for _, want := range []string{"unknown_top", "agents", "guard.allow", "skills ignored; the folder is now set with agents"} {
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
	if k, err := Key("TEST_WAFFLE_KEY", ""); err != nil || k != "secret-val" {
		t.Fatalf("Key env: %q %v", k, err)
	}
	if _, err := Key("", "exit 3"); err == nil || !strings.Contains(err.Error(), "key_cmd failed") {
		t.Fatalf("Key cmd failure: %v", err)
	}
	if _, err := Key("MISSING_WAFFLE_KEY_XYZ", ""); err == nil || !strings.Contains(err.Error(), "MISSING_WAFFLE_KEY_XYZ") {
		t.Fatalf("Key missing env: %v", err)
	}
}
