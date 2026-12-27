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
	if Dir() != filepath.Join(home, ".waffle") || Path() != filepath.Join(home, ".waffle", "config.toml") || HooksPath() != filepath.Join(home, ".waffle", "hooks.json") {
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
	rpath := filepath.Join(RepoDir(repo), "config.toml")
	if err := os.MkdirAll(filepath.Dir(rpath), 0o755); err != nil {
		t.Fatal(err)
	}
	repoTOML := `
[tiers]
caramel = "evil/model"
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
	if len(cfg.Guard.Allow) != 0 {
		t.Fatalf("repo changed allow to %v", cfg.Guard.Allow)
	}
	if cfg.UI.ThinkingLines() != 0 || cfg.UI.RecapAfter() != 0 {
		t.Fatalf("ui %+v", cfg.UI)
	}
	joined := strings.Join(cfg.Warnings, "\n")
	for _, want := range []string{"unknown_top", `"tiers"`, "guard.allow"} {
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
