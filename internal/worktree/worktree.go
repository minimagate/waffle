package worktree

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Checkout struct {
	Root   string
	Main   string
	Branch string
}

func Locate(dir string) (Checkout, bool) {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir").Output()
	if err != nil {
		return Checkout{}, false
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 2 {
		return Checkout{}, false
	}
	c := Checkout{Root: lines[0], Main: lines[0]}
	if common := lines[1]; filepath.Base(common) == ".git" {
		c.Main = filepath.Dir(common)
	}
	if b, err := exec.Command("git", "-C", dir, "branch", "--show-current").Output(); err == nil {
		c.Branch = strings.TrimSpace(string(b))
	}
	return c, true
}

func Folder(main string) string { return filepath.Join(main, ".waffle", "worktrees") }

func Path(main, name string) string {
	return filepath.Join(Folder(main), strings.ReplaceAll(name, "/", "-"))
}

func Name(main, root string) string {
	rel, err := filepath.Rel(Folder(main), root)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || strings.ContainsRune(rel, filepath.Separator) {
		return ""
	}
	return rel
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return text, fmt.Errorf("git %s: %s", args[0], text)
	}
	return text, nil
}

func Exclude(main string) error {
	common, err := git(main, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	file := filepath.Join(common, "info", "exclude")
	b, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	have := map[string]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		have[strings.TrimSpace(l)] = true
	}
	var add string
	for _, l := range []string{"/.waffle/active/", "/.waffle/worktrees/"} {
		if !have[l] {
			add += l + "\n"
		}
	}
	if add == "" {
		return nil
	}
	if len(b) > 0 && !strings.HasSuffix(string(b), "\n") {
		add = "\n" + add
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(add)
	return err
}

func DefaultBranch(main string) string {
	if ref, err := git(main, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil {
		return strings.TrimPrefix(ref, "origin/")
	}
	for _, b := range []string{"main", "master"} {
		if _, err := git(main, "rev-parse", "--verify", "--quiet", "refs/heads/"+b); err == nil {
			return b
		}
	}
	b, _ := git(main, "branch", "--show-current")
	return b
}

func base(main string) string {
	def := DefaultBranch(main)
	if def == "" {
		return "HEAD"
	}
	if _, err := git(main, "remote", "get-url", "origin"); err == nil {
		fetch := exec.Command("git", "-C", main, "fetch", "--quiet", "origin", def)
		fetch.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		done := make(chan error, 1)
		if fetch.Start() == nil {
			go func() { done <- fetch.Wait() }()
			select {
			case <-done:
			case <-time.After(20 * time.Second):
				_ = fetch.Process.Kill()
				<-done
			}
		}
		if _, err := git(main, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+def); err == nil {
			return "origin/" + def
		}
	}
	return def
}

type Made struct {
	Path   string
	Branch string
	Base   string
	New    bool
	Copied []string
}

func Create(main, name string, copy []string) (Made, error) {
	if _, err := git(main, "check-ref-format", "--branch", name); err != nil || strings.HasPrefix(name, "-") {
		return Made{}, fmt.Errorf("%q is not a valid branch name", name)
	}
	m := Made{Path: Path(main, name), Branch: name}
	for _, p := range []string{filepath.Join(main, ".waffle"), Folder(main), m.Path} {
		if st, err := os.Lstat(p); err == nil && st.Mode()&os.ModeSymlink != 0 {
			return m, fmt.Errorf("%s is a symlink; worktrees go only inside the repository", p)
		}
	}
	if err := Exclude(main); err != nil {
		return m, err
	}
	if _, err := os.Stat(m.Path); err == nil {
		if c, ok := Locate(m.Path); ok && c.Main == main {
			m.Branch = c.Branch
			return m, nil
		}
		return m, fmt.Errorf("%s exists but is not a worktree of this repository", m.Path)
	}
	args := []string{"worktree", "add", "--quiet"}
	if _, err := git(main, "rev-parse", "--verify", "--quiet", "refs/heads/"+name); err == nil {
		args = append(args, m.Path, name)
	} else {
		m.Base = base(main)
		args = append(args, "--no-track", "-b", name, m.Path, m.Base)
	}
	if _, err := git(main, args...); err != nil {
		return m, err
	}
	m.New = true
	for _, rel := range copy {
		ok, err := copyInto(main, m.Path, rel)
		if err != nil {
			return m, fmt.Errorf("copy %s: %w", rel, err)
		}
		if ok {
			m.Copied = append(m.Copied, rel)
		}
	}
	return m, nil
}

func copyInto(from, to, rel string) (bool, error) {
	rel = filepath.Clean(rel)
	first := strings.Split(filepath.ToSlash(rel), "/")[0]
	if filepath.IsAbs(rel) || rel == "." || first == ".." || first == ".git" || first == ".waffle" {
		return false, errors.New("only paths inside the repository, outside .git and .waffle, can be copied")
	}
	src, err := os.OpenRoot(from)
	if err != nil {
		return false, err
	}
	defer src.Close()
	if err := os.MkdirAll(to, 0o755); err != nil {
		return false, err
	}
	dst, err := os.OpenRoot(to)
	if err != nil {
		return false, err
	}
	defer dst.Close()
	rel = filepath.Clean(rel)
	top, err := src.Lstat(rel)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if _, err := dst.Lstat(rel); err == nil {
		return false, nil
	}
	if err == nil && top.Mode()&os.ModeSymlink != 0 {
		link, err := src.Readlink(rel)
		if err != nil {
			return true, err
		}
		if err := dst.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
			return true, err
		}
		return true, dst.Symlink(link, rel)
	}
	return true, fs.WalkDir(src.FS(), filepath.ToSlash(rel), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.Type()&os.ModeSymlink != 0:
			link, err := src.Readlink(p)
			if err != nil {
				return err
			}
			if err := dst.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			return dst.Symlink(link, p)
		case d.IsDir():
			return dst.MkdirAll(p, info.Mode().Perm())
		case !info.Mode().IsRegular():
			return nil
		}
		if err := dst.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		b, err := src.ReadFile(p)
		if err != nil {
			return err
		}
		return dst.WriteFile(p, b, info.Mode().Perm())
	})
}

func Dirty(root string) ([]string, error) {
	out, err := exec.Command("git", "-C", root, "status", "--porcelain", "-z", "--untracked-files=all").Output()
	if err != nil {
		return nil, err
	}
	var files []string
	parts := strings.Split(string(out), "\x00")
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		if len(p) < 4 {
			continue
		}
		files = append(files, filepath.Join(root, p[3:]))
		if p[0] == 'R' || p[0] == 'C' {
			i++
		}
	}
	return files, nil
}

func Remove(main, root string) (branchKept bool, err error) {
	if Name(main, root) == "" {
		return false, fmt.Errorf("%s is not one of this repository's worktrees", root)
	}
	dirty, err := Dirty(root)
	if err != nil {
		return false, err
	}
	if len(dirty) > 0 {
		return false, fmt.Errorf("%s has %d uncommitted changes: commit them, or keep the worktree", root, len(dirty))
	}
	branch := ""
	if c, ok := Locate(root); ok {
		branch = c.Branch
	}
	if _, err := git(main, "worktree", "remove", root); err != nil {
		return false, err
	}
	if branch == "" {
		return false, nil
	}
	_, err = git(main, "branch", "-d", branch)
	return err != nil, nil
}

type Tree struct {
	Path   string
	Branch string
}

func List(main string) []Tree {
	out, err := exec.Command("git", "-C", main, "worktree", "list", "--porcelain").Output()
	if err != nil {
		return nil
	}
	var list []Tree
	var cur Tree
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "worktree "):
			cur = Tree{Path: strings.TrimPrefix(line, "worktree ")}
		case strings.HasPrefix(line, "branch "):
			cur.Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		case line == "":
			if Name(main, cur.Path) != "" {
				list = append(list, cur)
			}
			cur = Tree{}
		}
	}
	if Name(main, cur.Path) != "" {
		list = append(list, cur)
	}
	return list
}

func Prune(main string, claimed func(root string) bool, olderThan time.Duration) []string {
	def := DefaultBranch(main)
	if def == "" {
		return nil
	}
	merged := map[string]bool{}
	for _, ref := range []string{def, "origin/" + def} {
		out, err := git(main, "branch", "--format=%(refname:short)", "--merged", ref)
		if err != nil {
			continue
		}
		for _, b := range strings.Fields(out) {
			merged[b] = true
		}
	}
	gone := map[string]bool{}
	if out, err := git(main, "branch", "--format=%(refname:short) %(upstream:track)"); err == nil {
		for _, l := range strings.Split(out, "\n") {
			if name, track, ok := strings.Cut(l, " "); ok && track == "[gone]" {
				gone[name] = true
			}
		}
	}
	var removed []string
	for _, t := range List(main) {
		if t.Branch == "" || t.Branch == def || !(merged[t.Branch] || gone[t.Branch]) || claimed(t.Path) {
			continue
		}
		if st, err := os.Stat(t.Path); err != nil || time.Since(st.ModTime()) < olderThan {
			continue
		}
		if _, err := Remove(main, t.Path); err == nil {
			removed = append(removed, Name(main, t.Path))
		}
	}
	return removed
}
