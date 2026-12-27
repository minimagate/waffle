package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDefaultIsTheShippedSettings(t *testing.T) {
	cfg := Default()
	if len(cfg.Models) != 0 {
		t.Fatalf("a clean slate has no models: %v", cfg.Models)
	}
	if cfg.Guard.Judge != FastModel || cfg.Guard.Fallback != MainModel || cfg.Compact.Model != FastModel || cfg.Guard.JudgeAPI != "chat" {
		t.Fatalf("config %+v", cfg)
	}
	if cfg.UI.ThinkingLines() != 2 || cfg.UI.RecapAfter() == 0 || !slices.Contains(cfg.Guard.Deny, "sudo *") {
		t.Fatalf("ui %+v deny %v", cfg.UI, cfg.Guard.Deny)
	}
}

func TestTheInstalledSettingsChangeNothing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WAFFLE_HOME", dir)
	wrote, err := InstallHome(dir)
	if err != nil || !slices.Equal(wrote, []string{"settings.toml"}) {
		t.Fatalf("install wrote %v %v", wrote, err)
	}
	for _, d := range []string{"skills", "agents", "WAFFLE.md"} {
		if _, err := os.Stat(filepath.Join(dir, d)); err == nil {
			t.Fatalf("a clean slate wrote %s", d)
		}
	}
	cfg, err := Load("")
	if err != nil || len(cfg.Warnings) > 0 {
		t.Fatalf("load: %v %v", err, cfg.Warnings)
	}
	want := Default()
	if len(cfg.Guard.Deny) != len(want.Guard.Deny) || len(cfg.Guard.Block) != 0 {
		t.Fatalf("installed settings differ: %+v", cfg.Guard)
	}
	if again, err := InstallHome(dir); err != nil || len(again) > 0 {
		t.Fatalf("second install wrote %v %v", again, err)
	}
}
