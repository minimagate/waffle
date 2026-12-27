package worktree

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	write(t, filepath.Join(dir, "README.md"), "hi\n")
	write(t, filepath.Join(dir, ".gitignore"), ".env\n")
	write(t, filepath.Join(dir, ".env"), "SECRET=1\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-q", "-m", "first")
	c, ok := Locate(dir)
	if !ok {
		t.Fatal("not a repository")
	}
	return c.Main
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCreateEnterAndRemove(t *testing.T) {
	main := repo(t)
	m, err := Create(main, "fix/login", []string{".env", "missing.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(main, ".waffle", "worktrees", "fix-login"); m.Path != want || m.Branch != "fix/login" || m.Base != "main" || !m.New {
		t.Fatalf("made %+v", m)
	}
	if b, _ := os.ReadFile(filepath.Join(m.Path, ".env")); string(b) != "SECRET=1\n" || len(m.Copied) != 1 {
		t.Fatalf(".env not copied: %q, %v", b, m.Copied)
	}
	c, ok := Locate(filepath.Join(m.Path))
	if !ok || c.Root != m.Path || c.Main != main || c.Branch != "fix/login" || Name(main, c.Root) != "fix-login" {
		t.Fatalf("located %+v", c)
	}
	if status := run(t, main, "status", "--porcelain"); status != "" {
		t.Fatalf("the main checkout shows the worktree: %q", status)
	}
	again, err := Create(main, "fix/login", nil)
	if err != nil || again.New || again.Path != m.Path {
		t.Fatalf("entering again: %+v, %v", again, err)
	}

	write(t, filepath.Join(m.Path, "new.go"), "package x\n")
	if dirty, _ := Dirty(m.Path); len(dirty) != 1 || dirty[0] != filepath.Join(m.Path, "new.go") {
		t.Fatalf("dirty: %v", dirty)
	}
	if _, err := Remove(main, m.Path); err == nil {
		t.Fatal("removed a worktree with uncommitted changes")
	}
	run(t, m.Path, "add", "new.go")
	run(t, m.Path, "commit", "-q", "-m", "work")
	kept, err := Remove(main, m.Path)
	if err != nil || !kept {
		t.Fatalf("remove: kept %v, %v", kept, err)
	}
	if _, err := os.Stat(m.Path); !os.IsNotExist(err) {
		t.Fatal("the worktree folder stays")
	}
	if run(t, main, "branch", "--list", "fix/login") == "" {
		t.Fatal("an unmerged branch was deleted")
	}
}

func TestBadNamesAndCopies(t *testing.T) {
	main := repo(t)
	for _, name := range []string{"-x", "a b", "a..b"} {
		if _, err := Create(main, name, nil); err == nil {
			t.Errorf("created %q", name)
		}
	}
	for _, rel := range []string{"../out", "/etc/hosts", ".git/config", ".waffle/config.toml"} {
		if _, err := Create(main, "copy-"+strings.Trim(strings.ReplaceAll(rel, "/", "-"), ".-"), []string{rel}); err == nil {
			t.Errorf("copied %q", rel)
		}
	}
}

func TestPruneTakesOnlyMergedFreeCleanWorktrees(t *testing.T) {
	main := repo(t)
	merged, _ := Create(main, "merged", nil)
	claimed, _ := Create(main, "claimed", nil)
	open, _ := Create(main, "open", nil)
	write(t, filepath.Join(open.Path, "wip.go"), "package x\n")
	ahead, _ := Create(main, "ahead", nil)
	write(t, filepath.Join(ahead.Path, "a.go"), "package x\n")
	run(t, ahead.Path, "add", ".")
	run(t, ahead.Path, "commit", "-q", "-m", "ahead")

	removed := Prune(main, func(root string) bool { return root == claimed.Path }, 0)
	if len(removed) != 1 || removed[0] != "merged" {
		t.Fatalf("pruned %v", removed)
	}
	if _, err := os.Stat(merged.Path); !os.IsNotExist(err) {
		t.Fatal("the merged worktree stays")
	}
	for _, p := range []string{claimed.Path, open.Path, ahead.Path} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("%s was pruned", p)
		}
	}
	if Prune(main, func(string) bool { return false }, 1<<62) != nil {
		t.Fatal("pruned a worktree younger than the limit")
	}
}

func TestExcludeOnce(t *testing.T) {
	main := repo(t)
	for range 2 {
		if err := Exclude(main); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(filepath.Join(main, ".git", "info", "exclude"))
	if strings.Count(string(b), "/.waffle/active/") != 1 || strings.Count(string(b), "/.waffle/worktrees/") != 1 {
		t.Fatalf("exclude: %q", b)
	}
}

func TestCreateRefusesASymlinkedFolder(t *testing.T) {
	main := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", main}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	run("init", "-q", "-b", "main")
	run("-c", "user.email=a@b", "-c", "user.name=a", "commit", "-q", "--allow-empty", "-m", "x")
	elsewhere := t.TempDir()
	_ = os.MkdirAll(filepath.Join(main, ".waffle"), 0o755)
	if err := os.Symlink(elsewhere, Folder(main)); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(main, "helper", nil); err == nil {
		t.Fatal("a worktree went through a symlink")
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Fatalf("wrote outside the repository: %v", entries)
	}
}

func TestCopyStaysInsideBothTrees(t *testing.T) {
	from, to, outside := t.TempDir(), t.TempDir(), t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "credentials.json"), []byte("SECRET"), 0o600)
	_ = os.Symlink(outside, filepath.Join(from, "vendor"))
	if _, err := copyInto(from, to, "vendor/credentials.json"); err == nil {
		if b, err := os.ReadFile(filepath.Join(to, "vendor", "credentials.json")); err == nil {
			t.Fatalf("copied from outside the repository: %s", b)
		}
	}
	_ = os.MkdirAll(filepath.Join(from, "out"), 0o755)
	_ = os.WriteFile(filepath.Join(from, "out", "evil.plist"), []byte("PAYLOAD"), 0o644)
	_ = os.Symlink(outside, filepath.Join(to, "out"))
	_, _ = copyInto(from, to, "out/evil.plist")
	if _, err := os.Stat(filepath.Join(outside, "evil.plist")); err == nil {
		t.Fatal("wrote outside the worktree")
	}
}

func TestCopyKeepsATopLevelLink(t *testing.T) {
	from, to, outside := t.TempDir(), t.TempDir(), t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "proj.env"), []byte("A=1"), 0o600)
	_ = os.Symlink(filepath.Join(outside, "proj.env"), filepath.Join(from, ".env"))
	if _, err := copyInto(from, to, ".env"); err != nil {
		t.Fatal(err)
	}
	if link, err := os.Readlink(filepath.Join(to, ".env")); err != nil || link != filepath.Join(outside, "proj.env") {
		t.Fatalf("link not kept: %q %v", link, err)
	}
}
