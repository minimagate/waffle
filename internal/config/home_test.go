package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDefaultIsTheShippedConfig(t *testing.T) {
	cfg := Default()
	if cfg.Tiers["caramel"] == "" || cfg.Tiers["butter"] == "" || cfg.Tiers["maple"] == "" {
		t.Fatalf("tiers %v", cfg.Tiers)
	}
	if cfg.Providers["go"].BaseURL == "" || cfg.Guard.Judge == "" || cfg.Guard.Fallback != DefaultTier || cfg.Compact.Model != HelperTier {
		t.Fatalf("config %+v", cfg)
	}
	if cfg.UI.ThinkingLines() != 2 || cfg.UI.RecapAfter() == 0 || !slices.Contains(cfg.Guard.Deny, "sudo *") {
		t.Fatalf("ui %+v deny %v", cfg.UI, cfg.Guard.Deny)
	}
}

func TestTheInstalledConfigChangesNothing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WAFFLE_HOME", dir)
	if _, err := InstallHome(dir); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load("")
	if err != nil || len(cfg.Warnings) > 0 {
		t.Fatalf("load: %v %v", err, cfg.Warnings)
	}
	want := Default()
	if len(cfg.Guard.Deny) != len(want.Guard.Deny) || len(cfg.Guard.Block) != 0 || cfg.Tiers["caramel"] != want.Tiers["caramel"] {
		t.Fatalf("installed config differs: %+v", cfg.Guard)
	}
}

func TestInstallHomeOnlyAddsWhatIsMissing(t *testing.T) {
	dir := t.TempDir()
	mine := filepath.Join(dir, "skills", "design")
	_ = os.MkdirAll(mine, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "WAFFLE.md"), []byte("Mine."), 0o644)
	wrote, err := InstallHome(dir)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "WAFFLE.md")); string(b) != "Mine." {
		t.Fatalf("overwrote WAFFLE.md: %q", b)
	}
	if _, err := os.Stat(filepath.Join(mine, "SKILL.md")); err == nil {
		t.Fatal("wrote into a skill folder the user already has")
	}
	for _, f := range []string{"config.toml", "agents/researcher.md", "skills/how-we-work"} {
		if !slices.Contains(wrote, f) {
			t.Errorf("did not add %s: %v", f, wrote)
		}
	}
	if st, err := os.Stat(filepath.Join(dir, "skills", "how-we-work", "scripts", "quiet")); err != nil || st.Mode()&0o100 == 0 {
		t.Fatalf("quiet is not executable: %v %v", st, err)
	}
	if again, err := InstallHome(dir); err != nil || len(again) > 0 {
		t.Fatalf("second install wrote %v %v", again, err)
	}
}
