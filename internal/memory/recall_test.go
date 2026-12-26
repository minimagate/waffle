package memory

import (
	"strings"
	"testing"

	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/session"
)

func TestUpdate(t *testing.T) {
	m := New(t.TempDir(), "acme")
	_, _ = m.Remember("project", "Deploys run on Fridays")
	_, _ = m.Remember("project", "Deploys need a review")
	if err := m.Update("project", "deploys", "x"); err == nil || !strings.Contains(err.Error(), "2 notes") {
		t.Fatalf("ambiguous update: %v", err)
	}
	if err := m.Update("project", "fridays", "Deploys run on Mondays"); err != nil {
		t.Fatal(err)
	}
	if got := m.Notes("project"); len(got) != 2 || !strings.HasPrefix(got[0], "Deploys run on Mondays (") {
		t.Fatalf("notes %v", got)
	}
	if err := m.Update("project", "tuesday", "y"); err == nil {
		t.Fatal("update without a match succeeded")
	}
}

func TestRecallSearchesNotesJournalAndSessions(t *testing.T) {
	data := t.TempDir()
	m := New(data, "acme")
	_, _ = m.Remember("project", "The billing worker retries three times")
	_ = m.Record(Entry{When: "Mon 7 Dec 2026 10:00", Session: "s-old", Text: "Moved the billing worker to a queue; the retry test is open."})
	mk := func(repo string, msgs ...model.Message) string {
		s, err := session.Create(data, session.Meta{Cwd: "/repo", Repo: repo})
		if err != nil {
			t.Fatal(err)
		}
		for _, msg := range msgs {
			_, _ = s.AppendMessage(msg)
		}
		s.Close()
		return s.ID
	}
	hit := mk("acme", model.UserText("why does the billing worker retry forever?"), model.Message{Role: model.Assistant, Blocks: []model.Block{{Type: model.Text, Text: "The billing worker had no backoff cap; I set it to 5 minutes in worker.go."}}})
	other := mk("globex", model.UserText("billing worker in another repo"))
	_ = mk("acme", model.UserText("rename the header"))

	out, err := m.Recall("billing worker", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"retries three times", "Moved the billing worker", "Session " + hit, "backoff cap", "  user: why does", "  waffle: The billing worker had no backoff cap"} {
		if !strings.Contains(out, want) {
			t.Errorf("recall missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, other) || strings.Contains(out, "rename the header") {
		t.Errorf("recall leaked another repo or an unrelated session:\n%s", out)
	}
	if out, _ := m.Recall("billing worker", hit); strings.Contains(out, "Session "+hit) {
		t.Error("recall returned the session it was asked to skip")
	}
	if out, _ := m.Recall("kubernetes", ""); !strings.HasPrefix(out, "Nothing") {
		t.Errorf("no-match result %q", out)
	}
	if out, err := m.Recall(" ", hit); err != nil || !strings.Contains(out, "Moved the billing worker") || !strings.Contains(out, "rename the header") || strings.Contains(out, "- "+hit) {
		t.Errorf("an empty query should list the latest work, skipping the current session: %v\n%s", err, out)
	}

	tr, err := m.Transcript(hit)
	if err != nil || !strings.Contains(tr, "[user] why does the billing worker") || !strings.Contains(tr, "[assistant] The billing worker had no backoff cap") {
		t.Fatalf("transcript %v %q", err, tr)
	}
	if _, err := m.Transcript(other); err == nil {
		t.Error("read a session from another repo")
	}
	if _, err := m.Transcript("../../etc/passwd"); err == nil {
		t.Error("read a path outside the sessions")
	}
	got := snippet(strings.Repeat("İ", 120)+" needle "+strings.Repeat("x", 500), []string{"needle"})
	if !strings.Contains(got, "needle") || len(got) > snippetWidth+100 {
		t.Fatalf("snippet failed on Unicode expansion/long token: len=%d %q", len(got), got)
	}
	comp, _ := session.Create(data, session.Meta{Cwd: "/repo", Repo: "acme"})
	_, _ = comp.AppendMessage(model.UserText("early secret marker"))
	a, _ := comp.AppendMessage(model.Message{Role: model.Assistant, Blocks: []model.Block{{Type: model.Text, Text: "early reply"}}})
	_, _ = comp.Append(session.Compaction, session.CompactionData{Summary: "short", KeptFrom: a.ID})
	comp.Close()
	if tr, err := m.Transcript(comp.ID); err != nil || !strings.Contains(tr, "early secret marker") {
		t.Fatalf("transcript lost pre-compaction history: %v %q", err, tr)
	}
}
