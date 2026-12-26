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
	dir := filepath.Join(home, ".waffle", "agents")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "scout.md"), []byte("---\nname: scout\ndescription: Maps code.\n---\nFind things."), 0o644)
	c := Load(filepath.Join(home, ".waffle"), home, map[string]string{})
	if len(c.Warnings) != 0 {
		t.Fatalf("warnings %v", c.Warnings)
	}
	if _, ok := c.Get("scout"); !ok {
		t.Fatal("scout not loaded")
	}
}
