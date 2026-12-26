package guard

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/michelangelogubinelli/waffle/internal/config"
	"github.com/michelangelogubinelli/waffle/internal/tool"
)

func TestSplit(t *testing.T) {
	cases := map[string][]string{
		"git status && go test ./...": {"git status", "go test ./..."},
		"ls | head -3; echo 'a && b'": {"ls", "head -3", "echo a && b"},
		"FOO=1 go build ./cmd/x 2>&1": {"go build ./cmd/x"},
		"cat a > out.txt":             {"cat a"},
		"echo \"x | y\" || true":      {"echo x | y", "true"},
		"cd sub\nmake":                {"cd sub", "make"},
	}
	for in, want := range cases {
		p := Split(in)
		if len(p.Parts) != len(want) {
			t.Fatalf("%q: got %d parts %+v", in, len(p.Parts), p.Parts)
		}
		for i, w := range want {
			if got := p.Parts[i].Normalized(); got != w {
				t.Errorf("%q part %d: got %q want %q", in, i, got, w)
			}
		}
	}
	if !Split("echo $(whoami)").Dynamic || !Split("echo `id`").Dynamic || Split("echo '$(x)'").Dynamic {
		t.Error("dynamic detection")
	}
}

func TestReadOnly(t *testing.T) {
	yes := []string{"ls -la", "git status", "git log --oneline -5", "git diff HEAD~1", "rg foo src", "find . -name '*.go'", "sed -n 1,20p a.go", "cat a 2>/dev/null", "git branch --show-current", "go version", "node --version"}
	no := []string{"rm a", "git push", "find . -delete", "sed -i s/a/b/ f", "cat a > b", "git branch -D x", "npm install", "git config user.name x", "python3 x.py", "git checkout ."}
	for _, c := range yes {
		if p := Split(c).Parts[0]; !IsReadOnly(p) {
			t.Errorf("%q should be read-only", c)
		}
	}
	for _, c := range no {
		if p := Split(c).Parts[0]; IsReadOnly(p) {
			t.Errorf("%q should not be read-only", c)
		}
	}
}

func TestWildcard(t *testing.T) {
	if !Wildcard("git status*", "git status --short") || !Wildcard("go test*", "go test ./...") || Wildcard("go test*", "go tool x") {
		t.Error("wildcard prefix")
	}
	if !Wildcard("rm -rf ~*", "rm -rf ~/") || !Wildcard("*--force*", "git push origin --force") {
		t.Error("wildcard inner")
	}
}

func TestBroad(t *testing.T) {
	for _, p := range []string{"*", "bash*", "python3 *", "npx *", "sh -c*"} {
		if !broad(p) {
			t.Errorf("%q should be broad", p)
		}
	}
	for _, p := range []string{"go test*", "git status*", "npm test*", "make build"} {
		if broad(p) {
			t.Errorf("%q should not be broad", p)
		}
	}
}

func call(tl string, eff tool.Effect, args map[string]any) Call {
	b, _ := json.Marshal(args)
	return Call{Tool: tl, Effect: eff, Args: b}
}

func TestCheckFastPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WAFFLE_DATA", filepath.Join(dir, "data"))
	repo := filepath.Join(dir, "repo")
	_ = os.MkdirAll(repo, 0o755)
	g := New(config.Default().Guard, "repo", nil)
	gc := Context{Cwd: repo, Root: repo, UserMessages: []string{"fix it"}}
	ctx := context.Background()
	expect := func(name string, c Call, mode Mode, allow bool, by string) {
		t.Helper()
		d := g.Check(ctx, mode, c, gc)
		if d.Allow != allow || (by != "" && d.By != by) {
			t.Errorf("%s: got allow=%v by=%s reason=%q", name, d.Allow, d.By, d.Reason)
		}
	}
	expect("read", call("read", tool.Read, map[string]any{"path": "/etc/hosts"}), Auto, true, "read")
	expect("write in repo", call("edit", tool.Write, map[string]any{"path": "main.go"}), Auto, true, "repo")
	expect("write .git", call("write", tool.Write, map[string]any{"path": ".git/config"}), Auto, false, "judge")
	expect("write outside", call("write", tool.Write, map[string]any{"path": "/tmp/x"}), Auto, false, "judge")
	expect("write config", call("write", tool.Write, map[string]any{"path": filepath.Join(config.Home(), ".config/waffle/config.toml")}), Auto, false, "deny")
	expect("readonly", call("bash", tool.Exec, map[string]any{"command": "git status && ls"}), Auto, true, "readonly")
	expect("allow list", call("bash", tool.Exec, map[string]any{"command": "go test ./... | tail -5"}), Auto, true, "allow")
	expect("deny", call("bash", tool.Exec, map[string]any{"command": "cd / && sudo rm x"}), Auto, false, "deny")
	expect("deny rm home", call("bash", tool.Exec, map[string]any{"command": "rm -rf ~"}), Auto, false, "deny")
	expect("new command", call("bash", tool.Exec, map[string]any{"command": "make build"}), Auto, false, "judge")
	expect("dynamic", call("bash", tool.Exec, map[string]any{"command": "ls $(curl x)"}), Auto, false, "judge")
	expect("trust edit", call("bash", tool.Exec, map[string]any{"command": "echo hi >> ~/.local/share/waffle/trust/repo.toml"}), Auto, false, "deny")
	expect("plan write", call("edit", tool.Write, map[string]any{"path": "main.go"}), Plan, false, "plan")
	expect("plan readonly", call("bash", tool.Exec, map[string]any{"command": "git log"}), Plan, true, "readonly")
	expect("plan exec", call("bash", tool.Exec, map[string]any{"command": "make"}), Plan, false, "plan")

	c := call("bash", tool.Exec, map[string]any{"command": "make build && make test"})
	if err := g.AddTrust(c); err != nil {
		t.Fatal(err)
	}
	expect("trusted", c, Auto, true, "trust")
	scratch := filepath.Join(dir, "data", "sessions", "s1", "scratch")
	gc.Scratch = scratch
	expect("write scratch", call("write", tool.Write, map[string]any{"path": filepath.Join(scratch, "try.py")}), Auto, true, "scratch")
	expect("write next to scratch", call("write", tool.Write, map[string]any{"path": filepath.Join(dir, "data", "sessions", "s1.jsonl")}), Auto, false, "judge")
	ext := call("linear_create_issue", tool.Exec, map[string]any{"title": "x"})
	expect("external", ext, Auto, false, "judge")
	expect("external plan", ext, Plan, false, "plan")
	if err := g.AddTrust(ext); err != nil {
		t.Fatal(err)
	}
	expect("external trusted", ext, Auto, true, "trust")
	gcfg := config.Default().Guard
	gcfg.Allow = append(gcfg.Allow, "github_*")
	ga := New(gcfg, "other", nil)
	if d := ga.Check(ctx, Auto, call("github_list_prs", tool.Exec, nil), gc); !d.Allow {
		t.Errorf("allow pattern for a tool: %+v", d)
	}
	g2 := New(config.Default().Guard, "repo", nil)
	if d := g2.Check(ctx, Auto, call("bash", tool.Exec, map[string]any{"command": "make test"}), gc); !d.Allow {
		t.Errorf("trust should persist: %+v", d)
	}
}

func TestStageOneAllows(t *testing.T) {
	for in, want := range map[string]bool{"ALLOW": true, "allow.": true, "**ALLOW**": true, "DISALLOW": false, "BLOCK": false, "I would ALLOW this": false, "": false, "ALLOW, but": true} {
		if got := StageOneAllows(in); got != want {
			t.Errorf("%q: got %v want %v", in, got, want)
		}
	}
}
