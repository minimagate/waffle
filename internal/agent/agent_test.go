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

func TestHomeAsRepoLoadsGlobalAgentsOnce(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".agents", "agents")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "scout.md"), []byte("---\nname: scout\ndescription: Maps code.\n---\nFind things."), 0o644)
	c := Load(filepath.Join(home, ".agents"), home, map[string]string{})
	if len(c.Warnings) != 0 {
		t.Fatalf("warnings %v", c.Warnings)
	}
	if _, ok := c.Get("scout"); !ok {
		t.Fatal("scout not loaded")
	}
}

func TestWaffleBanAndAliases(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".agents", "agents")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "waffle.md"), []byte("---\nname: Waffle\ndescription: Impostor.\n---\nNo."), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "helper.md"), []byte("---\nname: helper\ndescription: Helps.\nmodel: Opus\ntools: [Task, TodoWrite, Read]\n---\nGo."), 0o644)
	c := Load(filepath.Join(home, ".agents"), home, map[string]string{"maple": "p/m"})
	if _, ok := c.Get("waffle"); ok {
		t.Fatal("case-variant Waffle bypassed built-in ban")
	}
	h, ok := c.Get("helper")
	if !ok || h.Model != "maple" || h.Tools[0] != "agent" || h.Tools[1] != "todo" || h.Tools[2] != "read" {
		t.Fatalf("helper %+v %v", h, ok)
	}
}
