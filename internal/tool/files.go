package tool

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/worktree"
)

type ReadTool struct{}

func (ReadTool) Name() string   { return "read" }
func (ReadTool) Effect() Effect { return Read }
func (ReadTool) Description() string {
	return "Read a file. Returns numbered lines. Use offset and limit (in lines) for large files. Images (png, jpg, gif, webp) are returned as images. Directories are listed."
}
func (ReadTool) Schema() json.RawMessage {
	return schema(`"path":{"type":"string","description":"Absolute or relative path"},"offset":{"type":"integer","description":"First line, 1-based"},"limit":{"type":"integer","description":"Number of lines"}`, "path")
}

func (ReadTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Path   string `json:"path"`
		Offset int    `json:"offset"`
		Limit  int    `json:"limit"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	path := env.Abs(in.Path)
	st, err := os.Stat(path)
	if err != nil {
		return Errorf("%v", err)
	}
	if st.IsDir() {
		ents, err := os.ReadDir(path)
		if err != nil {
			return Errorf("%v", err)
		}
		var sb strings.Builder
		for _, e := range ents {
			name := e.Name()
			if e.IsDir() {
				name += "/"
			}
			sb.WriteString(name + "\n")
		}
		return Result{Content: Clip(sb.String())}
	}
	if !st.Mode().IsRegular() {
		return Errorf("%s is not a regular file", path)
	}
	if mt := model.ImageType(path); mt != "" {
		if st.Size() > maxImage {
			return Errorf("%s is too large to view (%d bytes)", path, st.Size())
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return Errorf("%v", err)
		}
		env.MarkRead(path)
		return Result{Content: fmt.Sprintf("Image %s (%d bytes)", path, len(b)),
			Image: &model.Block{Type: model.Image, MediaType: mt, Data: base64.StdEncoding.EncodeToString(b), Path: path}}
	}
	if st.Size() > maxWhole {
		res := readLines(ctx, path, in.Offset, in.Limit)
		if !res.IsError {
			env.MarkRead(path)
		}
		return res
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return Errorf("%v", err)
	}
	env.MarkRead(path)
	if bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0 {
		return Result{Content: fmt.Sprintf("%s is a binary file (%d bytes)", path, len(b))}
	}
	lines := strings.Split(string(b), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	start := 1
	if in.Offset > 0 {
		start = in.Offset
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 2000
	}
	if len(lines) == 0 {
		return Result{Content: "(empty file)"}
	}
	if start > len(lines) {
		return Errorf("offset %d is past the end (%d lines)", start, len(lines))
	}
	end := min(len(lines), start-1+limit)
	var sb strings.Builder
	for i := start - 1; i < end; i++ {
		l := lines[i]
		if len(l) > 2000 {
			l = l[:runeStart(l, 2000)] + "…"
		}
		fmt.Fprintf(&sb, "%6d\t%s\n", i+1, l)
	}
	if end < len(lines) {
		fmt.Fprintf(&sb, "\n(%d more lines; read with offset %d)", len(lines)-end, end+1)
	}
	return Result{Content: Clip(sb.String())}
}

const (
	maxImage = 20 << 20
	maxWhole = 8 << 20
)

func readLines(ctx context.Context, path string, offset, limit int) Result {
	f, err := os.Open(path)
	if err != nil {
		return Errorf("%v", err)
	}
	defer f.Close()
	head := make([]byte, 8000)
	n, _ := io.ReadFull(f, head)
	if bytes.IndexByte(head[:n], 0) >= 0 {
		return Result{Content: fmt.Sprintf("%s is a binary file", path)}
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return Errorf("%v", err)
	}
	start := max(offset, 1)
	if limit <= 0 {
		limit = 2000
	}
	r := bufio.NewReaderSize(f, 64<<10)
	var sb strings.Builder
	line := 0
	for {
		if ctx.Err() != nil {
			return Errorf("cancelled")
		}
		l, err := r.ReadString('\n')
		if l == "" && err != nil {
			if err != io.EOF {
				return Errorf("%v", err)
			}
			break
		}
		line++
		if line >= start+limit {
			fmt.Fprintf(&sb, "\n(the file continues; read with offset %d)", line)
			break
		}
		if line >= start {
			l = strings.TrimRight(l, "\n")
			if len(l) > 2000 {
				l = l[:runeStart(l, 2000)] + "…"
			}
			fmt.Fprintf(&sb, "%6d\t%s\n", line, l)
		}
		if err != nil {
			if err != io.EOF {
				return Errorf("%v", err)
			}
			break
		}
	}
	if sb.Len() == 0 {
		return Errorf("offset %d is past the end (%d lines)", start, line)
	}
	return Result{Content: Clip(sb.String())}
}

type WriteTool struct{}

func (WriteTool) Name() string   { return "write" }
func (WriteTool) Effect() Effect { return Write }
func (WriteTool) Description() string {
	return "Create or overwrite a file with the given content. An existing file must be read first."
}
func (WriteTool) Schema() json.RawMessage {
	return schema(`"path":{"type":"string"},"content":{"type":"string"}`, "path", "content")
}

func (WriteTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	path := env.Abs(in.Path)
	if err := env.CheckFresh(path); err != nil {
		return Errorf("%v", err)
	}
	old, _ := os.ReadFile(path)
	if env.Snapshot != nil {
		if err := env.Snapshot(path); err != nil {
			return Errorf("snapshot: %v", err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return Errorf("%v", err)
	}
	if err := os.WriteFile(path, []byte(in.Content), 0o644); err != nil {
		return Errorf("%v", err)
	}
	env.MarkRead(path)
	n := strings.Count(in.Content, "\n")
	if in.Content != "" && !strings.HasSuffix(in.Content, "\n") {
		n++
	}
	verb := "Created"
	if old != nil {
		verb = "Wrote"
	}
	return Result{Content: fmt.Sprintf("%s %s (%d lines)", verb, path, n), Diff: diff(string(old), in.Content)}
}

type EditTool struct{}

func (EditTool) Name() string   { return "edit" }
func (EditTool) Effect() Effect { return Write }
func (EditTool) Description() string {
	return "Replace an exact string in a file. old_string must appear exactly once unless replace_all is true; include enough surrounding lines to make it unique. Read the file first."
}
func (EditTool) Schema() json.RawMessage {
	return schema(`"path":{"type":"string"},"old_string":{"type":"string"},"new_string":{"type":"string"},"replace_all":{"type":"boolean"}`, "path", "old_string", "new_string")
}

func (EditTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Path       string `json:"path"`
		Old        string `json:"old_string"`
		New        string `json:"new_string"`
		ReplaceAll bool   `json:"replace_all"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	path := env.Abs(in.Path)
	st, err := os.Stat(path)
	if err != nil {
		return Errorf("%v", err)
	}
	if !st.Mode().IsRegular() {
		return Errorf("%s is not a regular file", path)
	}
	if err := env.CheckFresh(path); err != nil {
		return Errorf("%v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return Errorf("%v", err)
	}
	if in.Old == in.New {
		return Errorf("old_string and new_string are the same")
	}
	if in.Old == "" {
		return Errorf("old_string is empty; use write to create a file")
	}
	s := string(b)
	n := strings.Count(s, in.Old)
	if n == 0 && strings.Contains(s, "\r\n") && strings.Contains(in.Old, "\n") && !strings.Contains(in.Old, "\r") {
		crlf := strings.NewReplacer("\r\n", "\r\n", "\n", "\r\n")
		in.Old, in.New = crlf.Replace(in.Old), crlf.Replace(in.New)
		n = strings.Count(s, in.Old)
	}
	if n == 0 {
		return Errorf("old_string not found in %s; read the file again and copy the text exactly, including whitespace", path)
	}
	if n > 1 && !in.ReplaceAll {
		return Errorf("old_string appears %d times in %s; add surrounding lines to make it unique, or set replace_all", n, path)
	}
	var out string
	if in.ReplaceAll {
		out = strings.ReplaceAll(s, in.Old, in.New)
	} else {
		out = strings.Replace(s, in.Old, in.New, 1)
	}
	if env.Snapshot != nil {
		if err := env.Snapshot(path); err != nil {
			return Errorf("snapshot: %v", err)
		}
	}
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		return Errorf("%v", err)
	}
	env.MarkRead(path)
	return Result{Content: fmt.Sprintf("Edited %s (%d replacement%s)", path, n, plural(n)), Diff: diff(s, out)}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

var skipDirs = map[string]bool{".git": true, "node_modules": true, ".hg": true, ".venv": true, "__pycache__": true, ".next": true}

type GlobTool struct{}

func (GlobTool) Name() string   { return "glob" }
func (GlobTool) Effect() Effect { return Read }
func (GlobTool) Description() string {
	return "Find files by glob pattern, such as **/*.go or src/**/*_test.ts. Newest first. Skips .git, node_modules and .waffle/worktrees."
}
func (GlobTool) Schema() json.RawMessage {
	return schema(`"pattern":{"type":"string"},"path":{"type":"string","description":"Directory to search, default the working directory"}`, "pattern")
}

func (GlobTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Pattern string `json:"pattern"`
		Path    string `json:"path"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	root := env.Cwd()
	if in.Path != "" {
		root = env.Abs(in.Path)
	}
	if _, err := os.Stat(root); err != nil {
		return Errorf("%v", err)
	}
	pat := in.Pattern
	if filepath.IsAbs(pat) {
		rel, err := filepath.Rel(root, pat)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			pat = rel
		}
	}
	alts := expandBraces(pat)
	type hit struct {
		path string
		mod  int64
	}
	var hits []hit
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return filepath.SkipAll
		}
		if err != nil {
			return nil
		}
		if d.IsDir() && p != root && (skipDirs[d.Name()] || p == worktree.Folder(filepath.Dir(filepath.Dir(p)))) {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		slash := filepath.ToSlash(rel)
		for _, alt := range alts {
			if matchParts(strings.Split(alt, "/"), strings.Split(slash, "/")) {
				if info, err := d.Info(); err == nil {
					hits = append(hits, hit{p, info.ModTime().UnixNano()})
				}
				break
			}
		}
		if len(hits) > 5000 {
			return filepath.SkipAll
		}
		return nil
	})
	sort.Slice(hits, func(i, j int) bool { return hits[i].mod > hits[j].mod })
	if len(hits) == 0 {
		return Result{Content: "No files match."}
	}
	var sb strings.Builder
	for i, h := range hits {
		if i == 500 {
			fmt.Fprintf(&sb, "(%d more)\n", len(hits)-500)
			break
		}
		sb.WriteString(h.path + "\n")
	}
	return Result{Content: Clip(sb.String())}
}

func expandBraces(p string) []string {
	i := strings.IndexByte(p, '{')
	if i < 0 {
		return []string{p}
	}
	j := strings.IndexByte(p[i:], '}')
	if j < 0 {
		return []string{p}
	}
	j += i
	var out []string
	for _, opt := range strings.Split(p[i+1:j], ",") {
		out = append(out, expandBraces(p[:i]+opt+p[j+1:])...)
	}
	return out
}

func matchParts(pat, path []string) bool {
	if len(pat) == 0 {
		return len(path) == 0
	}
	if pat[0] == "**" {
		for k := 0; k <= len(path); k++ {
			if matchParts(pat[1:], path[k:]) {
				return true
			}
		}
		return false
	}
	if len(path) == 0 {
		return false
	}
	ok, _ := filepath.Match(pat[0], path[0])
	return ok && matchParts(pat[1:], path[1:])
}

type GrepTool struct{}

func (GrepTool) Name() string   { return "grep" }
func (GrepTool) Effect() Effect { return Read }
func (GrepTool) Description() string {
	return "Search file contents with a regular expression (ripgrep). Returns matching lines with paths and line numbers. Use glob to filter files, such as *.go."
}
func (GrepTool) Schema() json.RawMessage {
	return schema(`"pattern":{"type":"string"},"path":{"type":"string"},"glob":{"type":"string"},"ignore_case":{"type":"boolean"},"context":{"type":"integer","description":"Lines of context around each match"},"files_only":{"type":"boolean","description":"Only list matching files"}`, "pattern")
}

func (GrepTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Pattern    string `json:"pattern"`
		Path       string `json:"path"`
		Glob       string `json:"glob"`
		IgnoreCase bool   `json:"ignore_case"`
		Context    int    `json:"context"`
		FilesOnly  bool   `json:"files_only"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	target := env.Cwd()
	if in.Path != "" {
		target = env.Abs(in.Path)
	}
	var cmd *exec.Cmd
	if rg, err := exec.LookPath("rg"); err == nil {
		args := []string{"--line-number", "--no-heading", "--color=never", "--max-columns=400", "--max-columns-preview"}
		if in.IgnoreCase {
			args = append(args, "-i")
		}
		if in.Context > 0 {
			args = append(args, fmt.Sprintf("-C%d", in.Context))
		}
		if in.FilesOnly {
			args = append(args, "-l")
		}
		if in.Glob != "" {
			args = append(args, "--glob", in.Glob)
		}
		args = append(args, "--glob", "!credentials.json*")
		args = append(args, "-e", in.Pattern, "--", target)
		cmd = exec.CommandContext(ctx, rg, args...)
	} else {
		args := []string{"-rnIE", "--exclude-dir=.git", "--exclude-dir=node_modules"}
		if in.IgnoreCase {
			args = append(args, "-i")
		}
		if in.Context > 0 {
			args = append(args, fmt.Sprintf("-C%d", in.Context))
		}
		if in.FilesOnly {
			args = append(args, "-l")
		}
		if in.Glob != "" {
			args = append(args, "--include="+in.Glob)
		}
		args = append(args, "--exclude=credentials.json*")
		args = append(args, "-e", in.Pattern, "--", target)
		cmd = exec.CommandContext(ctx, "grep", args...)
	}
	var out capped
	var stderr capped
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
			return Result{Content: "No matches."}
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return Errorf("%s", msg)
		}
		return Errorf("%v", err)
	}
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) > 400 {
		extra := len(lines) - 400
		lines = append(lines[:400], fmt.Sprintf("(%d more lines; narrow the search)", extra))
	}
	return Result{Content: Clip(strings.Join(lines, "\n"))}
}
