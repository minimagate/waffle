package hook

import (
	"context"
	"strings"
	"testing"

	"github.com/michelangelogubinelli/waffle/internal/config"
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
