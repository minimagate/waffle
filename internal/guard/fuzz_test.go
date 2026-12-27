package guard

import (
	"encoding/json"
	"strings"
	"testing"
)

func FuzzSplitCommand(f *testing.F) {
	for _, s := range []string{"git status && go test ./...", "echo 'a && b' | wc -l", `FOO=1 bash -c "rm -rf /"`, "a $(b `c`) <(d) 2>&1 >| e &> f", "{ x; }; (y) || z", "\\\n#c\n'unterminated", `"\"`} {
		f.Add(s)
	}
	g := &Guard{}
	g.cfg.Deny = []string{"sudo *"}
	f.Fuzz(func(t *testing.T, cmd string) {
		for _, p := range splitCommand(cmd) {
			if p.Text == "" || strings.TrimSpace(p.Text) != p.Text {
				t.Fatalf("part %q of %q is not trimmed", p.Text, cmd)
			}
		}
		if strings.ContainsAny(cmd, "'\"\\`#<>{}$\n\r") {
			return
		}
		for _, sep := range []string{"; ", " && ", " || ", " | ", " & "} {
			if g.denied(cmd+sep+"sudo ls") == "" {
				t.Fatalf("sudo after %q in %q slipped past the deny rule", sep, cmd)
			}
		}
	})
}

func FuzzWildcard(f *testing.F) {
	for _, s := range []string{"", "git push --force", "a*b", "**"} {
		f.Add(s, s)
	}
	f.Fuzz(func(t *testing.T, pattern, s string) {
		wildcard(pattern, s)
		if !wildcard("*", s) {
			t.Fatalf("* does not match %q", s)
		}
		if !strings.Contains(s, "*") && !wildcard(s, s) {
			t.Fatalf("%q does not match itself", s)
		}
	})
}

func FuzzLastDecisionJSON(f *testing.F) {
	for _, s := range []string{`{"decision": "allow"}`, "think {\n} then {\"decision\":\"block\",\"reason\":\"no {\"}", `{"a": {"decision": "x"}`, `"}{"`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		got := lastDecisionJSON(text)
		if got == "" {
			return
		}
		var v struct {
			Decision string `json:"decision"`
		}
		if err := json.Unmarshal([]byte(got), &v); err != nil || v.Decision == "" {
			t.Fatalf("lastDecisionJSON(%q) = %q, not a decision", text, got)
		}
	})
}
