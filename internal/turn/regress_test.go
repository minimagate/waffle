package turn_test

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/fake"
	"github.com/minimagate/waffle/internal/knowledge"
	"github.com/minimagate/waffle/internal/session"
	"github.com/minimagate/waffle/internal/turn"
)

func orphans(req fake.Request) []string {
	known := map[string]bool{}
	var out []string
	for _, m := range req.Messages {
		for _, c := range m.ToolCalls {
			known[c.ID] = true
		}
		if m.Role == "tool" && !known[m.ToolCallID] {
			out = append(out, m.ToolCallID+"="+m.Text())
		}
	}
	return out
}

func dups(req fake.Request) []string {
	seen := map[string]int{}
	var out []string
	for _, m := range req.Messages {
		if m.Role == "tool" {
			seen[m.ToolCallID]++
			if seen[m.ToolCallID] == 2 {
				out = append(out, m.ToolCallID)
			}
		}
	}
	return out
}

func TestForkAgentSendsNoOrphanResults(t *testing.T) {
	r := newRig(t, setup{headless: true, files: map[string]string{
		"a.txt":                    "x",
		".waffle/agents/forker.md": "---\nname: forker\ndescription: forks\nmodel: maple\ncontext: fork\n---\nDo it.\n",
	}})
	r.llm.Script("maple", fake.Text("forked answer"))
	r.llm.Script("main",
		fake.Reply{Calls: []fake.Call{{Name: "read", Args: map[string]any{"path": "a.txt"}}, {Name: "agent", Args: map[string]any{"name": "forker", "description": "d", "task": "go"}}}},
		fake.Text("done"),
	)
	r.turn("fork it")
	reqs := r.llm.Requests("maple")
	if len(reqs) == 0 {
		t.Fatal("no child request")
	}
	if o := orphans(reqs[0]); len(o) > 0 {
		t.Errorf("orphan tool results sent to the provider: %v", o)
	}
}

func TestBangDuringToolKeepsPairs(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Handle("judge", fake.Allow)
	r.llm.Script("main", fake.Tool("bash", map[string]any{"command": "sleep 1"}), fake.Text("done"))
	r.send("wait a bit")
	r.waitFor(client.ToolStart, 1)
	if _, err := r.eng.Bang(context.Background(), "echo hi"); err != nil {
		t.Fatal(err)
	}
	r.end()
	reqs := r.llm.Requests("main")
	last := reqs[len(reqs)-1]
	if d := dups(last); len(d) > 0 {
		t.Errorf("duplicate tool results for %v", d)
	}
}

func TestFollowUpSurvivesInputAtTurnEnd(t *testing.T) {
	lost := 0
	for i := 0; i < 20; i++ {
		r := newRig(t, setup{})
		r.llm.Handle("main", func(req fake.Request) fake.Reply { return fake.Text("ok " + req.LastUser()) })
		r.send("first")
		r.eng.FollowUp(client.Parse("queued-follow-up", r.dir))
		for r.eng.Running() {
			runtime.Gosched()
		}
		r.send("typed-now")
		r.eng.Wait()
		time.Sleep(50 * time.Millisecond)
		r.eng.Wait()
		got := false
		for _, q := range r.llm.Requests("main") {
			if strings.Contains(q.LastUser(), "queued-follow-up") {
				got = true
			}
		}
		if !got {
			lost++
		}
	}
	if lost > 0 {
		t.Errorf("queued follow-up never ran in %d of 20 runs", lost)
	}
}

func TestSubagentBlocksStayWithTheSubagent(t *testing.T) {
	r := newRig(t, setup{headless: true, files: map[string]string{
		".waffle/agents/helper.md": "---\nname: helper\ndescription: helps\nmodel: maple\n---\nDo it.\n",
	}})
	r.llm.Handle("judge", fake.Block("not asked"))
	r.llm.Script("maple", fake.Tool("bash", map[string]any{"command": "make deploy"}), fake.Text("I needed make deploy."))
	r.llm.Script("main", fake.Tool("agent", map[string]any{"name": "helper", "description": "d", "task": "deploy"}), fake.Text("done"))
	r.turn("ask the helper")
	if _, ok := r.eng.LastBlocked(); ok {
		t.Error("a subagent's blocked call must not be offered to the user as the main agent's")
	}
	child := r.llm.Requests("maple")
	if len(child) < 2 || !strings.Contains(child[1].Last().Text(), "cannot override a subagent") {
		t.Errorf("the subagent was promised an override: %d requests", len(child))
	}
}

func TestForkedSubagentEmptyReplyIsNotStale(t *testing.T) {
	r := newRig(t, setup{headless: true, files: map[string]string{
		".waffle/agents/forker.md": "---\nname: forker\ndescription: forks\nmodel: maple\ncontext: fork\n---\nGo.\n",
	}})
	r.llm.Script("maple", fake.Reply{Text: "", Status: 500}, fake.Reply{Text: "", Status: 500}, fake.Reply{Text: "", Status: 500}, fake.Reply{Text: "", Status: 500})
	r.llm.Script("main",
		fake.Text("prior parent answer"),
		fake.Tool("agent", map[string]any{"name": "forker", "description": "d", "task": "check"}),
		fake.Text("done"),
	)
	r.turn("first")
	r.turn("second")
	reqs := r.llm.Requests("main")
	last := reqs[len(reqs)-1].Last().Text()
	if strings.Contains(last, "prior parent answer") {
		t.Fatalf("forked subagent returned stale parent answer: %s", last)
	}
}

func TestTitleSplitsLineBeforeTrim(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main", fake.Text("hi"))
	r.llm.Script("butter", fake.Text("\"Fix auth.\"\nDetails here."))
	r.turn("fix auth")
	title, err := r.eng.Title(context.Background())
	if err != nil || title != "Fix auth" {
		t.Fatalf("title = %q, %v", title, err)
	}
}

func TestRestoreUsageKeepsContext(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main", fake.Reply{Text: "ok", In: 1234, Out: 56})
	r.turn("hello")
	if r.eng.Usage().Context != 1290 {
		t.Fatalf("context = %d, want 1290", r.eng.Usage().Context)
	}
	r.eng.Close()
	sess2, err := session.Open(config.Dir(), r.sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer sess2.Close()
	eng2, err := turn.Open(context.Background(), turn.Setup{Config: r.cfg, Repo: knowledge.DetectRepo(r.dir), Cwd: r.dir, Session: sess2, Tier: "caramel"})
	if err != nil {
		t.Fatal(err)
	}
	defer eng2.Close()
	if eng2.Usage().Context != 1290 {
		t.Fatalf("restored context = %d, want 1290", eng2.Usage().Context)
	}
}

func TestSteeringPreservesAgentInstruction(t *testing.T) {
	r := newRig(t, setup{files: map[string]string{
		".waffle/agents/finder.md": "---\nname: finder\ndescription: finders\nmodel: maple\n---\nGo.\n",
	}})
	r.llm.Script("main",
		fake.Reply{Calls: []fake.Call{{Name: "bash", Args: map[string]any{"command": "sleep 0.3"}}}},
		fake.Text("ok"),
	)
	r.llm.Handle("judge", fake.Allow)
	r.send("start")
	r.waitFor(client.ToolStart, 1)
	r.eng.Submit(client.Parse("@finder check it", r.dir))
	r.end()
	reqs := r.llm.Requests("main")
	if len(reqs) < 2 || !strings.Contains(reqs[1].Last().Text(), "The user addressed @finder") {
		t.Fatalf("steering dropped @finder instruction: %+v", reqs)
	}
}
