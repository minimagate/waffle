package knowledge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMemory(t *testing.T) {
	m := NewMemory(t.TempDir(), "waffle")
	if n, err := m.Remember("user", "Prefers  short replies"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if n, _ := m.Remember("user", "prefers short replies"); n != 1 {
		t.Fatal("duplicate saved")
	}
	_, _ = m.Remember("project", "Uses Go 1.27")
	if _, err := m.Remember("team", "x"); err == nil {
		t.Fatal("bad scope accepted")
	}
	if got := m.Notes("user"); len(got) != 1 || !strings.HasPrefix(got[0], "Prefers short replies (") {
		t.Fatalf("notes %v", got)
	}
	p := m.prompt()
	if !strings.Contains(p, "About waffle:\n- Uses Go 1.27") {
		t.Fatalf("prompt %s", p)
	}
	if n, _ := m.Forget("project", "go 1.27"); n != 1 || len(m.Notes("project")) != 0 {
		t.Fatal("forget failed")
	}
}

func TestCommands(t *testing.T) {
	root := t.TempDir()
	repo := t.TempDir()
	write := func(p, s string) {
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(s), 0o644)
	}
	write(filepath.Join(root, "commands", "review.md"), "---\ndescription: Review a change\n---\nReview $ARGUMENTS carefully.")
	write(filepath.Join(repo, ".waffle", "commands", "ship.md"), "Ship it.")
	write(filepath.Join(repo, ".waffle", "commands", "review.md"), "Repo review of $ARGUMENTS.")
	k := Load(root, Repo{Name: "r", Root: repo}, t.TempDir())
	if got, ok := k.Expand("/review the guard"); !ok || got != "Repo review of the guard." {
		t.Fatalf("review: %q %v", got, ok)
	}
	if got, _ := k.Expand("/ship now"); got != "Ship it.\n\nnow" {
		t.Fatalf("ship: %q", got)
	}
	if _, ok := k.Expand("/usr/bin/true"); ok {
		t.Fatal("expanded a path")
	}
	if c := k.Commands(); len(c) != 2 || c[1].Description != "Ship it." {
		t.Fatalf("commands %+v", c)
	}
}
