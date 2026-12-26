package tool

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFileToolEdgeCases(t *testing.T) {
	dir := t.TempDir()
	env := NewEnv(dir, t.TempDir())
	ctx := context.Background()

	args, _ := json.Marshal(map[string]any{"path": "one.txt", "content": "single line"})
	res := WriteTool{}.Run(ctx, env, args)
	if res.IsError || !strings.Contains(res.Content, "(1 lines)") {
		t.Fatalf("write single line: %+v", res)
	}

	target := filepath.Join(dir, "unread.txt")
	_ = os.WriteFile(target, []byte("secret"), 0o644)
	eargs, _ := json.Marshal(map[string]any{"path": target, "old_string": "secret", "new_string": "x"})
	eres := EditTool{}.Run(ctx, env, eargs)
	if !eres.IsError || !strings.Contains(eres.Content, "not read") {
		t.Fatalf("edit unread: %+v", eres)
	}

	big := filepath.Join(dir, "big.txt")
	f, _ := os.Create(big)
	for range 100 {
		_, _ = f.WriteString("line\n")
	}
	f.Close()
	rres := ReadTool{}.Run(ctx, env, []byte(`{"path":"big.txt","offset":9999}`))
	if !rres.IsError {
		t.Fatalf("expected offset error: %+v", rres)
	}

	dotfile := filepath.Join(dir, "..foo")
	_ = os.WriteFile(dotfile, []byte("ok"), 0o644)
	gargs, _ := json.Marshal(map[string]any{"pattern": dotfile, "path": dir})
	gres := GlobTool{}.Run(ctx, env, gargs)
	if gres.IsError || !strings.Contains(gres.Content, "..foo") {
		t.Fatalf("glob ..foo: %+v", gres)
	}
	if mres := (GlobTool{}).Run(ctx, env, []byte(`{"pattern":"*","path":"missing-dir"}`)); !mres.IsError {
		t.Fatalf("glob missing dir should fail: %+v", mres)
	}
}

func TestCappedUTF8AndCutCount(t *testing.T) {
	var c capped
	_, _ = c.Write([]byte(strings.Repeat("a", outputLimit/2-1) + "é" + strings.Repeat("b", 100000)))
	s := c.String()
	if !c.Cut() || !utf8.ValidString(s) || !strings.Contains(s, "bytes cut") {
		t.Fatalf("capped cut=%v valid=%v len=%d", c.Cut(), utf8.ValidString(s), len(s))
	}
}
