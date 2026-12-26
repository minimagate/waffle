package knowledge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
	k := Load(root, Repo{Name: "r", Root: repo})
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

func TestScaffoldAndDocs(t *testing.T) {
	repo := t.TempDir()
	_ = os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("Use make."), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "CLAUDE.md"), []byte("ignored"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "WAFFLE.md"), []byte("Waffle notes."), 0o644)
	made, err := Scaffold(repo)
	if err != nil || len(made) != 4 {
		t.Fatalf("made %v %v", made, err)
	}
	if again, _ := Scaffold(repo); len(again) != 0 {
		t.Fatalf("second run made %v", again)
	}
	k := Load("", Repo{Name: "r", Root: repo})
	got := k.RepoInstructions()
	if !strings.Contains(got, `file="AGENTS.md"`) || !strings.Contains(got, "Waffle notes.") || strings.Contains(got, "ignored") || strings.Index(got, "AGENTS") > strings.Index(got, "WAFFLE") {
		t.Fatalf("instructions %s", got)
	}
	p := k.SetupPrompt(made)
	if !strings.Contains(p, "Waffle also reads AGENTS.md") || !strings.Contains(p, "improve it in place") {
		t.Fatalf("prompt %s", p)
	}
}

func TestSkillsFolderIsListed(t *testing.T) {
	root := t.TempDir()
	for name, dir := range map[string]string{"how-we-work": "skills", "mail": "extras"} {
		d := filepath.Join(root, dir, name)
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: About "+name+".\n---\nBody."), 0o644)
	}
	k := Load(root, Repo{Name: "r", Root: t.TempDir()})
	p := k.MainPrompt(Setting{Agents: []string{"scout: Maps code."}})
	if !strings.Contains(p, "- how-we-work: About how-we-work.") || strings.Contains(p, "- mail:") || !strings.Contains(p, "not described here: mail.") {
		t.Fatalf("skills in prompt:\n%s", p)
	}
	if !strings.Contains(p, "such as scout. To the user, call it Scout.") {
		t.Fatal("agent examples do not use the first agent")
	}
}

func TestLinkedSkillsAreFound(t *testing.T) {
	source := t.TempDir()
	root := t.TempDir()
	d := filepath.Join(source, "deliver")
	_ = os.MkdirAll(d, 0o755)
	_ = os.WriteFile(filepath.Join(d, "SKILL.md"), []byte("---\nname: deliver\ndescription: Ship work.\n---\nBody."), 0o644)
	_ = os.MkdirAll(filepath.Join(root, "skills"), 0o755)
	_ = os.Symlink(d, filepath.Join(root, "skills", "deliver"))
	_ = os.Symlink(filepath.Join(root, "skills"), filepath.Join(root, "skills", "loop"))
	k := Load(root, Repo{Name: "r", Root: t.TempDir()})
	if s := k.Skills(); len(s) != 1 || s[0].Name != "deliver" || !s[0].Listed {
		t.Fatalf("skills %+v", s)
	}
}

func TestHomeAsRepoLoadsGlobalKnowledgeOnce(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".waffle")
	_ = os.MkdirAll(filepath.Join(root, "commands"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "commands", "ship.md"), []byte("Ship it."), 0o644)
	d := filepath.Join(root, "skills", "deliver")
	_ = os.MkdirAll(d, 0o755)
	_ = os.WriteFile(filepath.Join(d, "SKILL.md"), []byte("---\nname: deliver\ndescription: Ship work.\n---\nBody."), 0o644)
	k := Load(root, Repo{Name: filepath.Base(home), Root: home})
	if len(k.Warnings) != 0 {
		t.Fatalf("warnings %v", k.Warnings)
	}
	if s := k.Skills(); len(s) != 1 || s[0].Scope != "core" {
		t.Fatalf("skills %+v", s)
	}
	if c := k.Commands(); len(c) != 1 {
		t.Fatalf("commands %+v", c)
	}
}

func TestFrontmatterAndTopLevelSymlink(t *testing.T) {
	meta, body := Frontmatter("---\n---\nhello")
	if len(meta) != 0 || body != "hello" {
		t.Fatalf("empty frontmatter: %+v %q", meta, body)
	}
	meta, body = Frontmatter("---\ntools:\n  - Read\n  - Grep\nquote: 'Use \"foo\"'\n---\nbody\n")
	if meta["tools"] != "Read, Grep" || meta["quote"] != `Use "foo"` || body != "body\n" {
		t.Fatalf("parsed: %+v %q", meta, body)
	}
	meta, _ = Frontmatter("---\ntools:\n- Read\n- Edit\n---\n")
	if meta["tools"] != "Read, Edit" {
		t.Fatalf("unindented list: %+v", meta)
	}
	realDir := t.TempDir()
	skillDir := filepath.Join(realDir, "demo")
	_ = os.MkdirAll(skillDir, 0o755)
	_ = os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: demo\ndescription: Demo.\n---\nBody."), 0o644)
	root := t.TempDir()
	_ = os.Symlink(realDir, filepath.Join(root, "core"))
	k := Load(root, Repo{Name: "r", Root: t.TempDir()})
	if s := k.Skills(); len(s) != 1 || s[0].Name != "demo" {
		t.Fatalf("top-level symlink skipped: %+v", s)
	}
	p := k.MainPrompt(Setting{Agents: []string{""}})
	if !strings.Contains(p, "<agents>") {
		t.Fatal("empty agent name failed")
	}
	if _, ok := k.Expand("/ship\nline2"); ok {
		t.Fatal("unknown command expanded")
	}
	_ = os.MkdirAll(filepath.Join(root, "commands"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "commands", "ship.md"), []byte("Run $ARGUMENTS"), 0o644)
	k2 := Load(root, Repo{Name: "r", Root: t.TempDir()})
	if got, ok := k2.Expand("/ship\tfast"); !ok || got != "Run fast" {
		t.Fatalf("tab expand: %q %v", got, ok)
	}
}
