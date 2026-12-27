package agent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/minimagate/waffle/internal/config"
)

func TestGetForgivesTheDisplayName(t *testing.T) {
	c := &Catalog{defs: map[string]Definition{"scout": {Name: "scout"}, "code-reviewer": {Name: "code-reviewer"}}}
	for in, want := range map[string]string{"scout": "scout", "Scout": "scout", " @scout ": "scout", "SCOUT": "scout", "Code reviewer": "code-reviewer"} {
		d, ok := c.Get(in)
		if !ok || d.Name != want {
			t.Errorf("Get(%q) = %q, %v", in, d.Name, ok)
		}
	}
	for _, in := range []string{"Second Opinion", "", "scouts"} {
		if _, ok := c.Get(in); ok {
			t.Errorf("Get(%q) found an agent", in)
		}
	}
}

func TestRepoAgentReplacesGlobal(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	for dir, desc := range map[string]string{filepath.Join(home, "agents"): "Global.", filepath.Join(repo, ".waffle", "agents"): "Repo."} {
		_ = os.MkdirAll(dir, 0o755)
		_ = os.WriteFile(filepath.Join(dir, "scout.md"), []byte("---\nname: scout\ndescription: "+desc+"\n---\nFind things."), 0o644)
	}
	c := Load(home, repo, map[string]string{})
	if d, ok := c.Get("scout"); !ok || d.Description != "Repo." || len(c.Warnings) != 1 {
		t.Fatalf("scout %+v, warnings %v", d, c.Warnings)
	}
}

func TestWaffleBanAndAliases(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "agents")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "waffle.md"), []byte("---\nname: Waffle\ndescription: Impostor.\n---\nNo."), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "helper.md"), []byte("---\nname: helper\ndescription: Helps.\nmodel: Opus\ntools: [Task, TodoWrite, Read]\n---\nGo."), 0o644)
	c := Load(home, t.TempDir(), map[string]string{"strong": "p/m"})
	if _, ok := c.Get("waffle"); ok {
		t.Fatal("case-variant Waffle bypassed built-in ban")
	}
	h, ok := c.Get("helper")
	if !ok || h.Model != "strong" || h.Tools[0] != "agent" || h.Tools[1] != "todo" || h.Tools[2] != "read" {
		t.Fatalf("helper %+v %v", h, ok)
	}
}

func TestStandardModelNamesMapOntoAliases(t *testing.T) {
	for _, c := range []struct {
		model   string
		aliases map[string]string
		want    string
	}{
		{"opus", map[string]string{"strong": "p/s", "main": "p/m"}, "strong"},
		{"opus", map[string]string{"main": "p/m"}, "main"},
		{"opus", map[string]string{"opus": "p/o", "strong": "p/s"}, "opus"},
		{"sonnet", map[string]string{"main": "p/m"}, "main"},
		{"haiku", map[string]string{"main": "p/m"}, "fast"},
		{"inherit", map[string]string{"main": "p/m"}, ""},
		{"p/x", map[string]string{}, "p/x"},
	} {
		if got := mapModel(c.model, c.aliases); got != c.want {
			t.Errorf("mapModel(%q, %v) = %q, want %q", c.model, c.aliases, got, c.want)
		}
	}
}

func TestACleanSlateHasNoAgents(t *testing.T) {
	home := t.TempDir()
	if _, err := config.InstallHome(home); err != nil {
		t.Fatal(err)
	}
	if c := Load(home, "", map[string]string{}); len(c.Names()) > 0 || len(c.Warnings) > 0 {
		t.Fatalf("agents %v warnings %v", c.Names(), c.Warnings)
	}
}

func TestNoAgentWithoutAFile(t *testing.T) {
	if names := Load(t.TempDir(), "", nil).Names(); len(names) > 0 {
		t.Fatalf("agents without files: %v", names)
	}
}
