package hook

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRun(t *testing.T) {
	h, warn := New([]Hook{
		{Event: PostToolUse, Matcher: "Edit|Write", Command: `echo "fmt $WAFFLE_PATH" >&2; exit 2`},
		{Event: PostToolUse, Command: "exit 0"},
		{Event: PreToolUse, Command: "echo broken; exit 1"},
		{Event: SessionStart, Matcher: "startup", Command: `cat | grep -o '"hook_event_name":"SessionStart"'`},
		{Event: PreToolUse, Matcher: "[bad", Command: "true"},
		{Event: Stop, Matcher: "anything", Command: "echo stop >&2; exit 2"},
	})
	if len(warn) != 1 {
		t.Fatalf("warnings %v", warn)
	}
	dir := t.TempDir()
	out := h.Run(context.Background(), Payload{Event: PostToolUse, Cwd: dir, Tool: "edit", Args: []byte(`{"path":"a.go"}`)})
	if out.Feedback != "fmt a.go" || len(out.Errors) != 0 {
		t.Fatalf("PostToolUse %+v", out)
	}
	if out := h.Run(context.Background(), Payload{Event: PostToolUse, Cwd: dir, Tool: "read"}); out.Feedback != "" {
		t.Fatalf("matched read: %+v", out)
	}
	out = h.Run(context.Background(), Payload{Event: PreToolUse, Cwd: dir, Tool: "bash"})
	if out.Feedback != "" || len(out.Errors) != 1 || !strings.Contains(out.Errors[0], "exited 1: broken") {
		t.Fatalf("PreToolUse %+v", out)
	}
	if out := h.Run(context.Background(), Payload{Event: SessionStart, Cwd: dir, Source: "startup"}); out.Context != `"hook_event_name":"SessionStart"` {
		t.Fatalf("SessionStart %+v", out)
	}
	if out := h.Run(context.Background(), Payload{Event: SessionStart, Cwd: dir, Source: "resume"}); out.Context != "" {
		t.Fatalf("startup matcher ran on resume: %+v", out)
	}
	if out := h.Run(context.Background(), Payload{Event: Stop, Cwd: dir}); out.Feedback != "stop" {
		t.Fatalf("Stop must ignore its matcher: %+v", out)
	}
	if h.Has(Event("SessionEnd")) || !h.Has(PreToolUse) {
		t.Fatal("Has is wrong")
	}
	var none *Hooks
	if none.Has(PreToolUse) || none.Run(context.Background(), Payload{Event: PreToolUse}).Feedback != "" {
		t.Fatal("nil hooks must be inert")
	}
}

func TestStandardFileAndJSONReplies(t *testing.T) {
	root := t.TempDir()
	file := `{"hooks":{
		"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"grep -q '\"tool_name\":\"Bash\"' && echo '{\"hookSpecificOutput\":{\"permissionDecision\":\"deny\",\"permissionDecisionReason\":\"no shell\"}}'"}]}],
		"UserPromptSubmit":[{"hooks":[{"type":"command","command":"true"}]}],
		"Stop":[{"hooks":[{"type":"command","command":"echo '{\"decision\":\"block\",\"reason\":\"run the tests\"}'"},{"type":"prompt","prompt":"judge it"}]}],
		"SessionStart":[{"hooks":[{"type":"command","command":"echo '{\"hookSpecificOutput\":{\"additionalContext\":\"peers: none\"}}'"}]}]
	}}`
	_ = os.WriteFile(filepath.Join(root, "hooks.json"), []byte(file), 0o644)
	h, warn := Load(filepath.Join(root, "hooks.json"))
	if len(warn) != 0 {
		t.Fatalf("warnings %v", warn)
	}
	dir := t.TempDir()
	if out := h.Run(context.Background(), Payload{Event: PreToolUse, Cwd: dir, Tool: "bash"}); out.Feedback != "no shell" {
		t.Fatalf("deny %+v", out)
	}
	if out := h.Run(context.Background(), Payload{Event: PreToolUse, Cwd: dir, Tool: "read"}); out.Feedback != "" {
		t.Fatalf("Bash matched read: %+v", out)
	}
	if out := h.Run(context.Background(), Payload{Event: Stop, Cwd: dir}); out.Feedback != "run the tests" {
		t.Fatalf("block %+v", out)
	}
	if out := h.Run(context.Background(), Payload{Event: SessionStart, Cwd: dir}); out.Context != "peers: none" {
		t.Fatalf("context %+v", out)
	}
	if none, warn := Load(filepath.Join(t.TempDir(), "hooks.json")); len(warn) != 0 || none.Has(Stop) {
		t.Fatalf("missing file: %v", warn)
	}
}

func TestAddKeepsTheFileStandard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hooks.json")
	_ = os.WriteFile(path, []byte(`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"peers"}]}]}}`), 0o644)
	if added, err := Add(path, SessionStart, "rex \"brief\""); !added || err != nil {
		t.Fatalf("add: %v %v", added, err)
	}
	if added, err := Add(path, SessionStart, "rex \"brief\""); added || err != nil {
		t.Fatalf("second add: %v %v", added, err)
	}
	b, _ := os.ReadFile(path)
	var f fileFormat
	if err := json.Unmarshal(b, &f); err != nil || len(f.Hooks["SessionStart"]) != 2 || f.Hooks["SessionStart"][1].Hooks[0].Command != `rex "brief"` {
		t.Fatalf("file %s: %v", b, err)
	}
}

func TestStuckHooksStop(t *testing.T) {
	h, _ := New([]Hook{{Event: Stop, Command: "sleep 6; echo late", Timeout: 1}})
	dir := t.TempDir()
	start := time.Now()
	out := h.Run(context.Background(), Payload{Event: Stop, Cwd: dir})
	if took := time.Since(start); took > 3*time.Second || len(out.Errors) != 1 || !strings.Contains(out.Errors[0], "timed out after 1s") {
		t.Fatalf("timeout took %s: %+v", took, out)
	}
	h, _ = New([]Hook{{Event: Stop, Command: "sleep 6; echo late"}})
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start = time.Now()
	out = h.Run(ctx, Payload{Event: Stop, Cwd: dir})
	if took := time.Since(start); took > 3*time.Second || len(out.Errors) != 1 || strings.Contains(out.Errors[0], "timed out") {
		t.Fatalf("cancel took %s: %+v", took, out)
	}
}

func TestCancelStopsChainAndOutputIsCapped(t *testing.T) {
	h, _ := New([]Hook{
		{Event: PostToolUse, Command: "echo one; sleep 2"},
		{Event: PostToolUse, Command: "echo two"},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	out := h.Run(ctx, Payload{Event: PostToolUse, Cwd: t.TempDir()})
	if strings.Contains(out.Context, "two") {
		t.Fatalf("second hook ran after cancel: %+v", out)
	}
	h2, _ := New([]Hook{{Event: PostToolUse, Command: "yes 1234567890 | head -c 500000 >&2; exit 2"}})
	out2 := h2.Run(context.Background(), Payload{Event: PostToolUse, Cwd: t.TempDir()})
	if len([]rune(out2.Feedback)) > maxOutput {
		t.Fatalf("hook output exceeded maxOutput: %d", len([]rune(out2.Feedback)))
	}
}
