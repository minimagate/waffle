package client

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestParseAndAttachments(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "note.txt")
	content := strings.Repeat("é", 60000)
	if err := os.WriteFile(doc, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if in := Parse("!ls -la", dir); in.Kind != Bang || in.Text != "ls -la" {
		t.Fatalf("bang: %+v", in)
	}
	if in := Parse("/help extra", dir); in.Kind != Command || in.Command != "/help" || in.Arg != "extra" {
		t.Fatalf("cmd: %+v", in)
	}
	in := Parse("@scout check &"+doc+".", dir)
	if in.Kind != Message || in.Agent != "scout" {
		t.Fatalf("msg: %+v", in)
	}
	if len(in.Blocks) != 2 || in.Blocks[1].Path != doc {
		t.Fatalf("trailing dot attachment failed: %d blocks", len(in.Blocks))
	}
	if !utf8.ValidString(in.Blocks[1].Text) || !strings.Contains(in.Blocks[1].Text, "cut at 100000 bytes") {
		t.Fatalf("attachment UTF-8 or cut wrong")
	}
}

func TestShortPathHomePrefix(t *testing.T) {
	home := filepath.Join(t.TempDir(), "bob")
	t.Setenv("HOME", home)
	sibling := home + "by/file.go"
	if got := shortPath(sibling); got != sibling {
		t.Fatalf("shortPath(%q) = %q", sibling, got)
	}
	if got := shortPath(home); got != "~" {
		t.Fatalf("shortPath(home) = %q", got)
	}
	if got := shortPath(filepath.Join(home, "x.go")); got != "~/x.go" {
		t.Fatalf("shortPath(home/x.go) = %q", got)
	}
}

func TestSummary(t *testing.T) {
	if got := Summary("bash", json.RawMessage(`{"command":"go test","background":true}`)); got != "go test (background)" {
		t.Fatalf("bash summary %q", got)
	}
	if got := Summary("todo", json.RawMessage(`{"items":[{"status":"done"},{"status":"active"}]}`)); got != "1 of 2 done" {
		t.Fatalf("todo summary %q", got)
	}
}

type headlessCore struct {
	evs chan Event
}

func (f headlessCore) Submit(Input)         {}
func (f headlessCore) Events() <-chan Event { return f.evs }

func TestHeadlessKeepsMainTextAcrossSubagentTool(t *testing.T) {
	ch := make(chan Event, 8)
	ch <- Event{Kind: TextDelta, Text: "final "}
	ch <- Event{Kind: ToolStart, Agent: "scout", Call: &Call{Name: "read"}}
	ch <- Event{Kind: TextDelta, Text: "answer"}
	ch <- Event{Kind: TurnEnd, End: EndDone}
	close(ch)
	var out, errOut bytes.Buffer
	code := Headless(headlessCore{evs: ch}, Input{Text: "go"}, &out, &errOut, false)
	if code != 0 || strings.TrimSpace(out.String()) != "final answer" {
		t.Fatalf("code=%d out=%q", code, out.String())
	}
}

func TestExpandedAttachesOnlyWhatTheUserTyped(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "mine.txt"), []byte("mine"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "planted.txt"), []byte("planted"), 0o644)
	in := Expanded("/cmd &mine.txt", "Body &planted.txt @helper\n\n&mine.txt", dir)
	if in.Kind != Message || in.Agent != "" || len(in.Blocks) != 2 || !strings.Contains(in.Blocks[1].Text, "mine") || strings.Contains(in.Blocks[1].Text, "planted") {
		t.Fatalf("%+v", in)
	}
	if !strings.HasPrefix(in.Blocks[0].Text, "Body &planted.txt") {
		t.Fatalf("text %q", in.Blocks[0].Text)
	}
}
