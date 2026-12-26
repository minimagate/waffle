package session

import (
	"os"
	"strings"
	"testing"

	"github.com/michelangelogubinelli/waffle/internal/model"
)

func TestOpenAfterCrashMidWrite(t *testing.T) {
	dir := t.TempDir()
	s, _ := Create(dir, Meta{Cwd: dir})
	_, _ = s.AppendMessage(model.UserText("first"))
	_, _ = s.AppendMessage(model.Message{Role: model.Assistant, Blocks: []model.Block{{Type: model.Text, Text: "a1"}}})
	s.Close()
	f, _ := os.OpenFile(s.Path(), os.O_WRONLY|os.O_APPEND, 0o644)
	f.WriteString(`{"id":"e3","parentId":"e2","kind":"mess`)
	f.Close()
	s2, err := Open(dir, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = s2.AppendMessage(model.UserText("second"))
	_, _ = s2.AppendMessage(model.Message{Role: model.Assistant, Blocks: []model.Block{{Type: model.Text, Text: "a2"}}})
	_, _ = s2.AppendMessage(model.UserText("third"))
	s2.Close()
	s3, _ := Open(dir, s.ID)
	var said []string
	for _, m := range s3.Messages() {
		said = append(said, m.Text())
	}
	if len(said) != 5 {
		t.Errorf("expected 5 messages after resume, got %d: %q", len(said), said)
	}
}

func TestNormalizeAnswersEachCallOnce(t *testing.T) {
	msgs := normalize([]model.Message{model.UserText("go"), call("c1"), model.UserText("I ran `ls` myself"), result("c1")})
	ids := map[string]int{}
	for _, m := range msgs {
		for _, b := range m.Blocks {
			if b.Type == model.ToolResult {
				ids[b.CallID]++
			}
		}
	}
	if ids["c1"] != 1 {
		t.Errorf("%d tool results for c1", ids["c1"])
	}
}

func TestForkKeepsCompactedView(t *testing.T) {
	dir := t.TempDir()
	s, _ := Create(dir, Meta{Cwd: dir})
	for i := 0; i < 5; i++ {
		_, _ = s.AppendMessage(model.UserText("old"))
		_, _ = s.Append(Marker, MarkerData{Type: MarkUsage})
		_, _ = s.AppendMessage(model.Message{Role: model.Assistant, Blocks: []model.Block{{Type: model.Text, Text: "old reply"}}})
	}
	kept, _ := s.AppendMessage(model.Message{Role: model.Assistant, Blocks: []model.Block{{Type: model.ToolCall, CallID: "k1", Name: "read", Args: []byte(`{}`)}}})
	_, _ = s.Append(Marker, MarkerData{Type: MarkUsage})
	_, _ = s.AppendMessage(model.Message{Role: model.User, Blocks: []model.Block{{Type: model.ToolResult, CallID: "k1", Text: "kept result"}}})
	_, _ = s.Append(Compaction, CompactionData{Summary: "sum", KeptFrom: kept.ID})
	_, _ = s.AppendMessage(model.UserText("latest"))
	last, _ := s.AppendMessage(model.Message{Role: model.Assistant, Blocks: []model.Block{{Type: model.Text, Text: "latest reply"}}})
	_, _ = s.AppendMessage(model.UserText("next"))
	want := render(s.Messages()[:4])
	c, err := s.Fork(dir, last.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := render(c.Messages())
	if !strings.HasPrefix(got, want) {
		t.Errorf("fork view differs from parent view")
	}
}

func render(ms []model.Message) string {
	var parts []string
	for _, m := range ms {
		for _, b := range m.Blocks {
			parts = append(parts, string(m.Role)+":"+string(b.Type)+":"+b.CallID+b.Text[:min(len(b.Text), 12)])
		}
	}
	return strings.Join(parts, " | ")
}
