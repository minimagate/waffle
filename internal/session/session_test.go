package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/minimagate/waffle/internal/model"
)

func call(id string) model.Message {
	return model.Message{Role: model.Assistant, Blocks: []model.Block{{Type: model.ToolCall, CallID: id, Name: "edit", Args: []byte(`{}`)}}}
}

func result(id string) model.Message {
	return model.Message{Role: model.User, Blocks: []model.Block{{Type: model.ToolResult, CallID: id, Text: "ok"}}}
}

func TestRewindRestoresFiles(t *testing.T) {
	dir := t.TempDir()
	s, err := Create(dir, Meta{Cwd: dir})
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "a.txt")
	_ = os.WriteFile(f, []byte("one"), 0o644)
	created := filepath.Join(dir, "new.txt")

	_, _ = s.AppendMessage(model.UserText("first"))
	_, _ = s.AppendMessage(model.Message{Role: model.Assistant, Blocks: []model.Block{{Type: model.Text, Text: "done"}}})
	_, _ = s.AppendMessage(model.UserText("change it"))
	_, _ = s.AppendMessage(call("c1"))
	_ = s.SaveSnapshot(f)
	_ = os.WriteFile(f, []byte("two"), 0o644)
	_ = s.SaveSnapshot(f)
	_ = os.WriteFile(f, []byte("three"), 0o644)
	_ = s.SaveSnapshot(created)
	_ = os.WriteFile(created, []byte("x"), 0o644)
	_, _ = s.AppendMessage(result("c1"))

	r, err := s.Rewind()
	if err != nil {
		t.Fatal(err)
	}
	if r.Text != "change it" || len(r.Restored) != 2 {
		t.Fatalf("rewound %+v", r)
	}
	if b, _ := os.ReadFile(f); string(b) != "one" {
		t.Errorf("a.txt = %q, want one", b)
	}
	if _, err := os.Stat(created); !os.IsNotExist(err) {
		t.Error("new.txt should be removed")
	}
	msgs := s.Messages()
	if len(msgs) != 2 || msgs[len(msgs)-1].Text() != "done" {
		t.Fatalf("path after rewind: %+v", msgs)
	}

	s2, err := Open(dir, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := s2.Messages(); len(got) != 2 {
		t.Fatalf("reopened path has %d messages", len(got))
	}
}

func TestBranchAndCompaction(t *testing.T) {
	dir := t.TempDir()
	s, _ := Create(dir, Meta{Cwd: dir})
	_, _ = s.AppendMessage(model.UserText("one"))
	_, _ = s.AppendMessage(model.Message{Role: model.Assistant, Blocks: []model.Block{{Type: model.Text, Text: "a1"}}})
	u2, _ := s.AppendMessage(model.UserText("two"))
	_, _ = s.AppendMessage(model.Message{Role: model.Assistant, Blocks: []model.Block{{Type: model.Text, Text: "a2"}}})

	if err := s.Branch(u2.ParentID); err != nil {
		t.Fatal(err)
	}
	_, _ = s.AppendMessage(model.UserText("two again"))
	msgs := s.Messages()
	if len(msgs) != 3 || msgs[2].Text() != "two again" {
		t.Fatalf("branch path: %+v", msgs)
	}
	if n := len(s.UserTree()); n != 3 {
		t.Fatalf("tree has %d user nodes, want 3", n)
	}

	_, _ = s.Append(Compaction, CompactionData{Summary: "did one", KeptFrom: path(s, "two again")})
	msgs = s.Messages()
	if len(msgs) != 1 || msgs[0].Role != model.User {
		t.Fatalf("after compaction: %+v", msgs)
	}
	if want := summaryPrefix + "did one"; msgs[0].Blocks[0].Text != want {
		t.Fatalf("summary block %q", msgs[0].Blocks[0].Text)
	}
	if msgs[0].Text() == "" || len(msgs[0].Blocks) != 2 {
		t.Fatalf("kept message should merge after the summary: %+v", msgs[0])
	}
}

func path(s *Session, text string) string {
	for _, e := range s.PathEntries() {
		if m, ok := DecodeMessage(e); ok && m.Text() == text {
			return e.ID
		}
	}
	return ""
}

func TestNormalizeFillsMissingResults(t *testing.T) {
	msgs := normalize([]model.Message{model.UserText("go"), call("c1"), model.UserText("stop")})
	if len(msgs) != 3 {
		t.Fatalf("got %d messages", len(msgs))
	}
	if b := msgs[2].Blocks[0]; b.Type != model.ToolResult || b.CallID != "c1" {
		t.Fatalf("missing result not inserted first: %+v", msgs[2])
	}
}

func TestFork(t *testing.T) {
	dir := t.TempDir()
	s, _ := Create(dir, Meta{Cwd: dir})
	_, _ = s.AppendMessage(model.UserText("one"))
	a, _ := s.AppendMessage(model.Message{Role: model.Assistant, Blocks: []model.Block{{Type: model.Text, Text: "a1"}}})
	_, _ = s.AppendMessage(model.UserText("two"))
	c, err := s.Fork(dir, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Messages(); len(got) != 2 || got[1].Text() != "a1" {
		t.Fatalf("fork: %+v", got)
	}
}

func TestPrunedKeepsShortAndAgentResults(t *testing.T) {
	long := strings.Repeat("x", pruneMin+1)
	m := Pruned(model.Message{Role: model.User, Blocks: []model.Block{
		{Type: model.ToolResult, Name: "read", Text: long},
		{Type: model.ToolResult, Name: "agent", Text: long},
		{Type: model.ToolResult, Name: "bash", Text: "short"},
		{Type: model.Image, Path: "/a.png", Data: "AAAA"},
	}})
	if !strings.HasPrefix(m.Blocks[0].Text, "[Output cleared") || m.Blocks[1].Text != long || m.Blocks[2].Text != "short" {
		t.Fatalf("pruned %+v", m.Blocks[:3])
	}
	if m.Blocks[3].Type != model.Text || m.Blocks[3].Said() {
		t.Fatalf("image %+v", m.Blocks[3])
	}
}

func TestListPrefersTheSessionTitle(t *testing.T) {
	dir := t.TempDir()
	s, err := Create(dir, Meta{Cwd: dir})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = s.AppendMessage(model.UserText("can you look at why the login page sends me back home"))
	list, _ := List(dir, dir)
	if len(list) != 1 || list[0].Title != "can you look at why the login page sends me back home" {
		t.Fatalf("got %+v, want the first message before a title exists", list)
	}
	_, _ = s.Append(Marker, MarkerData{Type: MarkTitle, Text: "Fix the login redirect"})
	_, _ = s.AppendMessage(call("c1"))
	_, _ = s.AppendMessage(result("c1"))
	list, _ = List(dir, dir)
	if len(list) != 1 || list[0].Title != "Fix the login redirect" {
		t.Fatalf("got %+v, want the saved title", list)
	}
	if got := len(s.Messages()); got != 3 {
		t.Fatalf("the title marker changed the messages: got %d, want 3", got)
	}
	s.Close()
}

func TestSessionHardening(t *testing.T) {
	dir := t.TempDir()
	s, err := Create(dir, Meta{Cwd: dir})
	if err != nil {
		t.Fatal(err)
	}
	execFile := filepath.Join(dir, "run.sh")
	_ = os.WriteFile(execFile, []byte("#!/bin/sh\n"), 0o755)
	_, _ = s.AppendMessage(model.UserText("first"))
	_ = s.SaveSnapshot(execFile)
	_ = os.WriteFile(execFile, []byte("changed"), 0o600)
	if _, err := s.Rewind(); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(execFile); err != nil || st.Mode().Perm() != 0o755 {
		t.Fatalf("rewind lost mode: %v %o", err, st.Mode().Perm())
	}
	for range 205 {
		_, _ = s.AppendMessage(model.Message{Role: model.Assistant, Blocks: []model.Block{{Type: model.Text, Text: "step"}}})
	}
	_, _ = s.Append(Marker, MarkerData{Type: MarkTitle, Text: "Late Title"})
	_ = s.Close()
	list, _ := List(dir, dir)
	if len(list) != 1 || list[0].Title != "Late Title" {
		t.Fatalf("late title missed: %+v", list)
	}
	ro, err := Load(dir, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ro.AppendMessage(model.UserText("nope")); err == nil {
		t.Fatal("read-only session accepted append")
	}
	if _, err := ro.Fork(dir, "missing-id"); err == nil {
		t.Fatal("fork accepted missing entry id")
	}
}
