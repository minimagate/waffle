package tool

import "testing"

func TestDiffRemovalsFirst(t *testing.T) {
	got := diff("a\nimport \"fmt\"\nb\n", "a\nimport (\n\t\"fmt\"\n)\nb\n")
	want := " 1\ta\n-2\timport \"fmt\"\n+2\timport (\n+3\t\t\"fmt\"\n+4\t)\n 5\tb\n"
	if got != want {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
	if got := diff("same\nline\n", "same\nline\n"); got != "" {
		t.Fatalf("identical diff should be empty, got %q", got)
	}
}
