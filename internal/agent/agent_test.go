package agent

import (
	"os"
	"path/filepath"
	"testing"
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
	c := Load(home, t.TempDir(), map[string]string{"maple": "p/m"})
	if _, ok := c.Get("waffle"); ok {
		t.Fatal("case-variant Waffle bypassed built-in ban")
	}
	h, ok := c.Get("helper")
	if !ok || h.Model != "maple" || h.Tools[0] != "agent" || h.Tools[1] != "todo" || h.Tools[2] != "read" {
		t.Fatalf("helper %+v %v", h, ok)
	}
}
