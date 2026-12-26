package tool

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestBashDoesNotWaitForDetachedChildren(t *testing.T) {
	env := NewEnv(t.TempDir(), "", t.TempDir())
	start := time.Now()
	res := BashTool{}.Run(context.Background(), env, []byte(`{"command":"sleep 20 & echo started"}`))
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("took %s", took)
	}
	if res.IsError || !strings.Contains(res.Content, "started") {
		t.Fatalf("result %+v", res)
	}
}

func TestBashExitCodeAndCwd(t *testing.T) {
	dir := t.TempDir()
	env := NewEnv(dir, "", t.TempDir())
	res := BashTool{}.Run(context.Background(), env, []byte(`{"command":"mkdir -p a/b && cd a/b && false"}`))
	if !res.IsError || !strings.Contains(res.Content, "[exit 1]") {
		t.Fatalf("result %+v", res)
	}
	if !strings.HasSuffix(env.Cwd(), "/a/b") {
		t.Errorf("cwd %s", env.Cwd())
	}
}

func TestBashOutputStaysBounded(t *testing.T) {
	env := NewEnv(t.TempDir(), "", t.TempDir())
	res := BashTool{}.Run(context.Background(), env, []byte(`{"command":"echo first; head -c 50000000 /dev/zero | tr '\\0' 'é'; echo; echo last"}`))
	if len(res.Content) > 3*OutputLimit || !strings.HasPrefix(res.Content, "first") || !strings.HasSuffix(res.Content, "last") || !strings.Contains(res.Content, "cut") {
		t.Fatalf("got %d bytes, starts %q ends %q", len(res.Content), res.Content[:20], res.Content[len(res.Content)-20:])
	}
	if !utf8.ValidString(res.Content) {
		t.Error("output split a character")
	}
}

func TestReadBounds(t *testing.T) {
	dir := t.TempDir()
	env := NewEnv(dir, "", t.TempDir())
	if res := (ReadTool{}).Run(context.Background(), env, []byte(`{"path":"/dev/zero"}`)); !res.IsError || !strings.Contains(res.Content, "not a regular file") {
		t.Fatalf("device: %+v", res)
	}
	big := filepath.Join(dir, "big.log")
	f, _ := os.Create(big)
	for i := 1; i <= 400000; i++ {
		fmt.Fprintf(f, "line %d of a long log file\n", i)
	}
	f.Close()
	res := ReadTool{}.Run(context.Background(), env, []byte(`{"path":"big.log","offset":300000,"limit":3}`))
	if res.IsError || !strings.Contains(res.Content, "line 300000 of") || !strings.Contains(res.Content, "line 300002 of") || strings.Contains(res.Content, "line 300003 of") || !strings.Contains(res.Content, "offset 300003") {
		t.Fatalf("big file: %s", res.Content)
	}
}

func TestBashSyntaxErrorsReadLikeTheCommand(t *testing.T) {
	dir := t.TempDir()
	env := NewEnv(dir, "", t.TempDir())
	res := BashTool{}.Run(context.Background(), env, []byte(`{"command":"for a in x #5; do echo $a; done"}`))
	if !res.IsError || strings.Contains(res.Content, "waffle") || !strings.Contains(res.Content, "line 1") {
		t.Fatalf("result %+v", res)
	}
	res = BashTool{}.Run(context.Background(), env, []byte(`{"command":"mkdir -p a && cd a && exit 3"}`))
	if !strings.Contains(res.Content, "[exit 3]") || !strings.HasSuffix(env.Cwd(), "/a") {
		t.Fatalf("result %+v, cwd %s", res, env.Cwd())
	}
}

func TestAgentSchemaListsTheNames(t *testing.T) {
	s := string(AgentTool{Names: []string{"advisor", "scout"}}.Schema())
	if !strings.Contains(s, `"enum":["advisor","scout"]`) {
		t.Fatalf("schema %s", s)
	}
	if strings.Contains(string(AgentTool{}.Schema()), "enum") {
		t.Fatal("enum without names")
	}
}
