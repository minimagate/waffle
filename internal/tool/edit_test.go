package tool

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEditCases(t *testing.T) {
	dir := t.TempDir()
	env := NewEnv(dir, t.TempDir())
	ctx := context.Background()
	edit := func(name, body string, args map[string]any) (Result, string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		env.MarkRead(p)
		args["path"] = name
		b, _ := json.Marshal(args)
		res := EditTool{}.Run(ctx, env, b)
		after, _ := os.ReadFile(p)
		return res, string(after)
	}
	for _, c := range []struct {
		name, body string
		args       map[string]any
		want       string
		fails      string
	}{
		{"crlf", "one\r\ntwo\r\nthree\r\n", map[string]any{"old_string": "one\ntwo", "new_string": "uno\ndos"}, "uno\r\ndos\r\nthree\r\n", ""},
		{"crlf exact", "a\r\nb\r\n", map[string]any{"old_string": "a\r\nb", "new_string": "c"}, "c\r\n", ""},
		{"twice", "x = 1\nx = 1\n", map[string]any{"old_string": "x = 1", "new_string": "x = 2"}, "x = 1\nx = 1\n", "appears 2 times"},
		{"replace all", "x = 1\nx = 1\n", map[string]any{"old_string": "x = 1", "new_string": "x = 2", "replace_all": true}, "x = 2\nx = 2\n", ""},
		{"missing", "abc\n", map[string]any{"old_string": "abd", "new_string": "x"}, "abc\n", "not found"},
		{"same", "abc\n", map[string]any{"old_string": "abc", "new_string": "abc"}, "abc\n", "the same"},
		{"empty", "abc\n", map[string]any{"old_string": "", "new_string": "x"}, "abc\n", "empty"},
		{"unicode", "café ☕\n", map[string]any{"old_string": "☕", "new_string": "🧇"}, "café 🧇\n", ""},
		{"no newline at end", "last", map[string]any{"old_string": "last", "new_string": "final"}, "final", ""},
	} {
		res, after := edit(c.name+".txt", c.body, c.args)
		if c.fails == "" && res.IsError || c.fails != "" && (!res.IsError || !strings.Contains(res.Content, c.fails)) {
			t.Errorf("%s: %+v", c.name, res)
		}
		if after != c.want {
			t.Errorf("%s: file is %q, want %q", c.name, after, c.want)
		}
	}

	p := filepath.Join(dir, "changed.txt")
	_ = os.WriteFile(p, []byte("v1\n"), 0o644)
	env.MarkRead(p)
	later := time.Now().Add(2 * time.Second)
	_ = os.WriteFile(p, []byte("v2\n"), 0o644)
	_ = os.Chtimes(p, later, later)
	res := EditTool{}.Run(ctx, env, []byte(`{"path":"changed.txt","old_string":"v2","new_string":"v3"}`))
	if b, _ := os.ReadFile(p); !res.IsError || string(b) != "v2\n" {
		t.Errorf("an edit to a file changed since it was read: %+v, file %q", res, b)
	}
}
