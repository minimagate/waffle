package tool

import (
	"context"
	"strings"
	"testing"
	"time"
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
