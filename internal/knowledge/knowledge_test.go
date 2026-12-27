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
	k := Load(root, Repo{Name: "r", Git: true, Root: repo})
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

func TestRepoInstructions(t *testing.T) {
	repo := t.TempDir()
	_ = os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("Use make."), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "CLAUDE.md"), []byte("ignored"), 0o644)
	k := Load("", Repo{Name: "r", Git: true, Root: repo})
	if got := k.RepoInstructions(); !strings.Contains(got, `file="AGENTS.md"`) || strings.Contains(got, "ignored") {
		t.Fatalf("instructions %s", got)
	}
	_ = os.WriteFile(filepath.Join(repo, "WAFFLE.md"), []byte("Waffle notes."), 0o644)
	k = Load("", Repo{Name: "r", Git: true, Root: repo})
	if got := k.RepoInstructions(); !strings.Contains(got, "Waffle notes.") || strings.Contains(got, "Use make.") {
		t.Fatalf("WAFFLE.md must replace AGENTS.md: %s", got)
	}
	only := t.TempDir()
	_ = os.WriteFile(filepath.Join(only, "CLAUDE.md"), []byte("Claude notes."), 0o644)
	if got := Load("", Repo{Name: "r", Git: true, Root: only}).RepoInstructions(); !strings.Contains(got, "Claude notes.") {
		t.Fatalf("CLAUDE.md fallback: %s", got)
	}
}

func TestSetUpMakesTheRepoFolderAndAsksForWaffleMD(t *testing.T) {
	repo := t.TempDir()
	_ = os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("Use make."), 0o644)
	k := Load("", Repo{Name: "r", Git: true, Root: repo})
	made, p, err := k.SetUp()
	if err != nil || strings.Join(made, " ") != ".waffle/skills/ .waffle/agents/ .waffle/commands/ .waffle/config.toml" {
		t.Fatalf("made %v %v", made, err)
	}
	if b, _ := os.ReadFile(filepath.Join(repo, ".waffle", "config.toml")); !strings.Contains(string(b), "[guard]") {
		t.Fatalf("config %s", b)
	}
	if !strings.Contains(p, "Your part is WAFFLE.md") || !strings.Contains(p, "Read what is written: AGENTS.md with any files they import") || !strings.Contains(p, "Write WAFFLE.md") || !strings.Contains(p, "- Layout:") {
		t.Fatalf("prompt %s", p)
	}
	_ = os.WriteFile(filepath.Join(repo, "WAFFLE.md"), []byte("Old notes."), 0o644)
	again, p, err := k.SetUp()
	if err != nil || len(again) != 0 || !strings.Contains(p, "WAFFLE.md exists: rework it in place") {
		t.Fatalf("second run made %v %v: %s", again, err, p)
	}
	if _, _, err := Load("", Repo{Name: "r", Root: t.TempDir()}).SetUp(); err == nil {
		t.Fatal("set up outside git")
	}
}

func TestGlobalInstructionsPreferWaffle(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("Shared."), 0o644)
	if k := Load(root, Repo{Name: "r", Git: true, Root: t.TempDir()}); k.Global.Text != "Shared." {
		t.Fatalf("global %+v", k.Global)
	}
	_ = os.WriteFile(filepath.Join(root, "WAFFLE.md"), []byte("Waffle only."), 0o644)
	if k := Load(root, Repo{Name: "r", Git: true, Root: t.TempDir()}); k.Global.Text != "Waffle only." {
		t.Fatalf("global %+v", k.Global)
	}
}

func TestEverySkillIsListed(t *testing.T) {
	root := t.TempDir()
	repo := t.TempDir()
	for _, d := range []string{filepath.Join(root, "skills", "how-we-work"), filepath.Join(root, "extras", "mail"), filepath.Join(repo, ".waffle", "skills", "deploy"), filepath.Join(root, "skills", "how-we-work", "references", "deep")} {
		_ = os.MkdirAll(d, 0o755)
		name := filepath.Base(d)
		_ = os.WriteFile(filepath.Join(d, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: About "+name+".\n---\nBody."), 0o644)
	}
	k := Load(root, Repo{Name: "r", Git: true, Root: repo})
	p := k.MainPrompt(Setting{Agents: []string{"scout: Maps code."}})
	if !strings.Contains(p, "- how-we-work: About how-we-work.") || !strings.Contains(p, "- deploy: About deploy.") || strings.Contains(p, "mail") || strings.Contains(p, "deep") {
		t.Fatalf("skills in prompt:\n%s", p)
	}
	if !strings.Contains(p, "such as scout. To the user, call it Scout.") {
		t.Fatal("agent examples do not use the first agent")
	}
}

func TestRepoSkillShadowsGlobal(t *testing.T) {
	root := t.TempDir()
	repo := t.TempDir()
	for _, d := range []string{filepath.Join(root, "skills", "deliver"), filepath.Join(repo, ".waffle", "skills", "deliver")} {
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "SKILL.md"), []byte("---\nname: deliver\ndescription: From "+d+".\n---\nBody."), 0o644)
	}
	k := Load(root, Repo{Name: "r", Git: true, Root: repo})
	if s := k.Skills(); len(s) != 1 || s[0].Scope != "repo" || len(k.Warnings) != 1 {
		t.Fatalf("skills %+v warnings %v", s, k.Warnings)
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
	k := Load(root, Repo{Name: "r", Git: true, Root: t.TempDir()})
	if s := k.Skills(); len(s) != 1 || s[0].Name != "deliver" {
		t.Fatalf("skills %+v", s)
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
	_ = os.Symlink(realDir, filepath.Join(root, "skills"))
	k := Load(root, Repo{Name: "r", Git: true, Root: t.TempDir()})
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
	k2 := Load(root, Repo{Name: "r", Git: true, Root: t.TempDir()})
	if got, ok := k2.Expand("/ship\tfast"); !ok || got != "Run fast" {
		t.Fatalf("tab expand: %q %v", got, ok)
	}
}

func TestHomeIsNeverReadAsARepo(t *testing.T) {
	home := t.TempDir()
	waffle := filepath.Join(home, ".waffle")
	t.Setenv("WAFFLE_HOME", waffle)
	for _, d := range []string{filepath.Join(waffle, "skills", "deliver")} {
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "SKILL.md"), []byte("---\nname: deliver\ndescription: Ship work.\n---\nBody."), 0o644)
	}
	_ = os.WriteFile(filepath.Join(waffle, "AGENTS.md"), []byte("Global rules."), 0o644)
	_ = os.WriteFile(filepath.Join(home, "AGENTS.md"), []byte("Home notes."), 0o644)
	for _, repo := range []Repo{DetectRepo(home), DetectRepo(waffle), {Name: "dotfiles", Root: home, Git: true}} {
		cwd := repo.Root
		k := Load(waffle, repo)
		if len(k.Warnings) != 0 || k.RepoDoc.Text != "" || k.Global.Text != "Global rules." {
			t.Fatalf("from %s: warnings %v, repo doc %q", cwd, k.Warnings, k.RepoDoc.Text)
		}
		if s := k.Skills(); len(s) != 1 || s[0].Scope != "global" {
			t.Fatalf("from %s: skills %+v", cwd, s)
		}
	}
}
