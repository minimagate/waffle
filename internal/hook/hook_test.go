package hook

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/minimagate/waffle/internal/config"
)

func TestRun(t *testing.T) {
	h, warn := New([]config.Hook{
		{Event: "after_tool", Tools: []string{"edit", "write"}, Command: `echo "fmt $WAFFLE_PATH"; exit 2`},
		{Event: "after_tool", Command: "exit 0"},
		{Event: "before_tool", Command: "echo broken; exit 1"},
		{Event: "session_start", Command: `cat | grep -o '"event":"session_start"'`},
		{Event: "nope", Command: "true"},
	})
	if len(warn) != 1 {
		t.Fatalf("warnings %v", warn)
	}
	dir := t.TempDir()
	out := h.Run(context.Background(), Payload{Event: AfterTool, Cwd: dir, Tool: "edit", Args: []byte(`{"path":"a.go"}`)})
	if out.Feedback != "fmt a.go" || len(out.Errors) != 0 {
		t.Fatalf("after_tool %+v", out)
	}
	if out := h.Run(context.Background(), Payload{Event: AfterTool, Cwd: dir, Tool: "read"}); out.Feedback != "" {
		t.Fatalf("matched read: %+v", out)
	}
	out = h.Run(context.Background(), Payload{Event: BeforeTool, Cwd: dir, Tool: "bash"})
	if out.Feedback != "" || len(out.Errors) != 1 || !strings.Contains(out.Errors[0], "exited 1: broken") {
		t.Fatalf("before_tool %+v", out)
	}
	if out := h.Run(context.Background(), Payload{Event: SessionStart, Cwd: dir}); out.Context != `"event":"session_start"` {
		t.Fatalf("session_start %+v", out)
	}
	if h.Has(TurnEnd) || !h.Has(BeforeTool) {
		t.Fatal("Has is wrong")
	}
	var none *Hooks
	if none.Has(BeforeTool) || none.Run(context.Background(), Payload{Event: BeforeTool}).Feedback != "" {
		t.Fatal("nil hooks must be inert")
	}
}

func TestStuckHooksStop(t *testing.T) {
	h, _ := New([]config.Hook{{Event: "turn_end", Command: "sleep 6; echo late", Timeout: 1}})
	dir := t.TempDir()
	start := time.Now()
	out := h.Run(context.Background(), Payload{Event: TurnEnd, Cwd: dir})
	if took := time.Since(start); took > 3*time.Second || len(out.Errors) != 1 || !strings.Contains(out.Errors[0], "timed out after 1s") {
		t.Fatalf("timeout took %s: %+v", took, out)
	}
	h, _ = New([]config.Hook{{Event: "turn_end", Command: "sleep 6; echo late"}})
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start = time.Now()
	out = h.Run(ctx, Payload{Event: TurnEnd, Cwd: dir})
	if took := time.Since(start); took > 3*time.Second || len(out.Errors) != 1 || strings.Contains(out.Errors[0], "timed out") {
		t.Fatalf("cancel took %s: %+v", took, out)
	}
}

func TestHookGlobWarningAndCancelStopsChain(t *testing.T) {
	h, warn := New([]config.Hook{
		{Event: "before_tool", Tools: []string{"[bad"}, Command: "true"},
		{Event: "after_tool", Command: "echo one; sleep 2"},
		{Event: "after_tool", Command: "echo two"},
	})
	if len(warn) != 1 || !strings.Contains(warn[0], "invalid tool pattern") {
		t.Fatalf("warnings %v", warn)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	out := h.Run(ctx, Payload{Event: AfterTool, Cwd: t.TempDir()})
	if strings.Contains(out.Context, "two") {
		t.Fatalf("second hook ran after cancel: %+v", out)
	}
	h2, _ := New([]config.Hook{{Event: "after_tool", Command: "yes 1234567890 | head -c 500000; exit 2"}})
	out2 := h2.Run(context.Background(), Payload{Event: AfterTool, Cwd: t.TempDir()})
	if len([]rune(out2.Feedback)) > maxOutput {
		t.Fatalf("hook output exceeded maxOutput: %d", len([]rune(out2.Feedback)))
	}
}
