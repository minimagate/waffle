package memory

import (
	"strings"
	"testing"
)

func TestNotes(t *testing.T) {
	m := New(t.TempDir(), "waffle")
	if n, err := m.Remember("user", "Prefers  short replies"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if n, _ := m.Remember("user", "prefers short replies"); n != 1 {
		t.Fatal("duplicate saved")
	}
	if _, err := m.Remember("team", "x"); err == nil {
		t.Fatal("bad scope accepted")
	}
	if got := m.Notes("user"); len(got) != 1 || !strings.HasPrefix(got[0], "Prefers short replies (") {
		t.Fatalf("notes %v", got)
	}
	_, _ = m.Remember("project", "Uses Go 1.27")
	_, _ = m.Remember("project", "Tests use Go's testing package")
	if _, err := m.Forget("project", "go"); err == nil || !strings.Contains(err.Error(), "2 notes") {
		t.Fatalf("ambiguous forget: %v", err)
	}
	if n, err := m.Forget("project", "go 1.27"); n != 1 || err != nil || len(m.Notes("project")) != 1 {
		t.Fatalf("forget: %d %v", n, err)
	}
	for i := 0; i < noteLimit+5; i++ {
		_, _ = m.Remember("project", strings.Repeat("x", i+1))
	}
	if got := m.Notes("project"); len(got) != noteLimit || !strings.HasPrefix(got[len(got)-1], strings.Repeat("x", noteLimit+5)+" (") {
		t.Fatalf("cap kept %d notes", len(got))
	}
}

func TestJournalAndPrompt(t *testing.T) {
	m := New(t.TempDir(), "acme")
	if p := m.Prompt(); !strings.Contains(p, "first session together") {
		t.Fatalf("empty prompt %s", p)
	}
	_ = m.Record(Entry{When: "Mon 1", Session: "s1", Text: "Built the parser."})
	_ = m.Record(Entry{When: "Tue 2", Session: "s2", Text: "Fixed the lexer.\nLeft: docs."})
	_ = m.Record(Entry{When: "Wed 3", Session: "s1", Text: "Parser again, now with tests."})
	j := m.Journal()
	if len(j) != 2 || j[0].Session != "s2" || j[1].Text != "Parser again, now with tests." {
		t.Fatalf("journal %+v", j)
	}
	_, _ = m.Remember("user", "Likes tabs")
	p := m.Prompt()
	if !strings.Contains(p, "- Wed 3: Parser again") || strings.Index(p, "Wed 3") > strings.Index(p, "Tue 2") || !strings.Contains(p, "Fixed the lexer. Left: docs.") {
		t.Fatalf("prompt %s", p)
	}
	if !strings.Contains(p, "About the user:\n- Likes tabs") {
		t.Fatalf("prompt notes %s", p)
	}
}

func TestParseReflection(t *testing.T) {
	r, err := parseReflection("Sure.\n```json\n{\"journal\": \"Did X.\", \"user\": {\"add\": [\"a\"], \"drop\": [2]}, \"project\": {\"add\": [], \"drop\": []}}\n```")
	if err != nil || r.Journal != "Did X." || r.User.Add[0] != "a" || r.User.Drop[0] != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := parseReflection("no json here"); err == nil {
		t.Fatal("accepted non-JSON")
	}
	if r, err := parseReflection(`{"journal":"truncated","user":{"add":["keep"]`); err != nil || r.Journal != "truncated" {
		t.Fatalf("repaired truncated reflection failed: %+v %v", r, err)
	}
}

func TestUndatedPreservesParentheticalAndJournalSanitizes(t *testing.T) {
	if got := Undated("Uses Postgres (v16)"); got != "Uses Postgres (v16)" {
		t.Fatalf("Undated stripped non-date: %q", got)
	}
	if got := Undated("Uses Postgres (v16) (2026-12-26)"); got != "Uses Postgres (v16)" {
		t.Fatalf("Undated failed on dated note: %q", got)
	}
	m := New(t.TempDir(), "acme")
	_ = m.Record(Entry{When: "Mon 1", Session: "s1", Text: "Line one.\n## Fake Heading\nLine two."})
	if j := m.Journal(); len(j) != 1 || !strings.Contains(j[0].Text, "### Fake Heading") {
		t.Fatalf("journal split on heading: %+v", j)
	}
	if _, err := m.Forget("badscope", "x"); err == nil {
		t.Fatal("Forget accepted bad scope")
	}
}
