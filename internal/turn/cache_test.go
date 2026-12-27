package turn_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/minimagate/waffle/internal/fake"
)

func extends(t *testing.T, prev, cur fake.Request) {
	t.Helper()
	if !bytes.Equal(prev.Raw.Tools, cur.Raw.Tools) {
		t.Errorf("the tools changed between requests")
	}
	if len(cur.Raw.Messages) < len(prev.Raw.Messages) {
		t.Fatalf("the request shrank from %d to %d messages", len(prev.Raw.Messages), len(cur.Raw.Messages))
	}
	for i, m := range prev.Raw.Messages {
		if !bytes.Equal(m, cur.Raw.Messages[i]) {
			t.Fatalf("message %d changed between requests:\nbefore %s\nafter  %s", i, m, cur.Raw.Messages[i])
		}
	}
}

func TestEveryRequestExtendsTheLastOne(t *testing.T) {
	r := newRig(t, setup{files: map[string]string{"a.txt": "alpha\n", "b.txt": "beta\n"}})
	r.llm.Handle("judge", fake.Allow)
	r.llm.Script("main",
		fake.Reply{Reasoning: "Read a first.", Calls: []fake.Call{{Name: "read", Args: map[string]any{"path": "a.txt"}}, {Name: "read", Args: map[string]any{"path": "b.txt"}}}},
		fake.Reply{Reasoning: "Now edit.", Text: "Editing a.txt.", Calls: []fake.Call{{Name: "edit", Args: map[string]any{"path": "a.txt", "old_string": "alpha", "new_string": "gamma"}}}},
		fake.Reply{Reasoning: "Done.", Text: "Changed alpha to gamma."},
		fake.Reply{Reasoning: "Check it.", Calls: []fake.Call{{Name: "bash", Args: map[string]any{"command": "cat a.txt"}}}},
		fake.Reply{Reasoning: "It holds.", Text: "It says gamma."},
	)
	r.turn("change alpha to gamma")
	if _, err := r.eng.Bang(context.Background(), "echo between"); err != nil {
		t.Fatal(err)
	}
	r.turn("check it")
	reqs := r.llm.Requests("main")
	if len(reqs) != 5 {
		t.Fatalf("%d main requests", len(reqs))
	}
	for i := 1; i < len(reqs); i++ {
		extends(t, reqs[i-1], reqs[i])
	}
	if !strings.Contains(string(reqs[4].Raw.Messages[2]), "Read a first.") {
		t.Errorf("the first turn's reasoning was dropped: %s", reqs[4].Raw.Messages[2])
	}
	r.noPending()
}

func TestForkSendsTheParentsPrefix(t *testing.T) {
	r := newRig(t, setup{headless: true, files: map[string]string{
		"a.txt":                    "x",
		".waffle/agents/forker.md": "---\nname: forker\ndescription: forks\ncontext: fork\n---\nDo it.\n",
	}})
	r.llm.Script("main",
		fake.Reply{Reasoning: "Look first.", Calls: []fake.Call{{Name: "read", Args: map[string]any{"path": "a.txt"}}}},
		fake.Reply{Reasoning: "Fork it.", Calls: []fake.Call{{Name: "agent", Args: map[string]any{"name": "forker", "description": "d", "task": "count the lines"}}}},
		fake.Reply{Calls: []fake.Call{{Name: "memory", Args: map[string]any{"action": "add", "text": "x"}}}},
		fake.Text("forked answer"),
		fake.Text("done"),
	)
	r.turn("fork it")
	reqs := r.llm.Requests("main")
	if len(reqs) != 5 {
		t.Fatalf("%d main requests", len(reqs))
	}
	parent, fork := reqs[1], reqs[2]
	if !bytes.Equal(parent.Raw.Messages[0], fork.Raw.Messages[0]) {
		t.Errorf("the fork's system prompt differs from the parent's")
	}
	extends(t, parent, fork)
	if !strings.Contains(fork.Last().Text(), "You are now a fork") || !strings.Contains(fork.Last().Text(), "count the lines") {
		t.Errorf("the fork's task: %s", fork.Last().Text())
	}
	if res := reqs[3].Results(); len(res) != 1 || !strings.Contains(firstValue(res), "not available to the forker agent") {
		t.Errorf("a fork's memory call: %v", res)
	}
	r.noPending()
}

func firstValue(m map[string]string) string {
	for _, v := range m {
		return v
	}
	return ""
}

func TestSessionsInOneRepoShareThePromptPrefix(t *testing.T) {
	r := newRig(t, setup{live: true, files: map[string]string{"WAFFLE.md": "# Acme\n\nRun make test.\n"}})
	p := r.peer()
	a, b := r.eng.Prompt(), p.eng.Prompt()
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	if end := strings.Index(a, "</instructions>"); end < 0 || n < end {
		t.Errorf("two sessions' prompts part at byte %d, before the repository's instructions end at %d:\n%s", n, end, a[n:min(len(a), n+200)])
	}
}
