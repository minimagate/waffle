package turn_test

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/michelangelogubinelli/waffle/internal/client"
	"github.com/michelangelogubinelli/waffle/internal/fake"
	"github.com/michelangelogubinelli/waffle/internal/tool"
)

func TestFinishedAgentTakesAFollowUp(t *testing.T) {
	r := newRig(t, setup{headless: true})
	r.llm.Script("maple", fake.Text("First answer: tabs."), fake.Text("Second answer: four wide."))
	r.llm.Script("main",
		fake.Tool("agent", map[string]any{"name": "advisor", "description": "check", "task": "Tabs or spaces?"}),
		fake.Tool("jobs", map[string]any{"action": "send", "id": "advisor-1", "message": "How wide?"}),
		fake.Text("Tabs, four wide."),
	)
	r.turn("ask the advisor")
	if res := r.lastResult(); !strings.Contains(res.Text, "Second answer") {
		t.Fatalf("follow-up result %q", res.Text)
	}
	child := r.llm.Requests("maple")
	if len(child) != 2 {
		t.Fatalf("%d advisor requests", len(child))
	}
	var seen []string
	for _, m := range child[1].Messages {
		seen = append(seen, m.Text())
	}
	all := strings.Join(seen, "\n")
	if !strings.Contains(all, "Tabs or spaces?") || !strings.Contains(all, "First answer: tabs.") || !strings.Contains(child[1].LastUser(), "How wide?") {
		t.Errorf("the advisor lost its context: %q", all)
	}
}

func TestRunningAgentReadsAMessage(t *testing.T) {
	r := newRig(t, setup{})
	release := make(chan struct{})
	var mu sync.Mutex
	n := 0
	r.llm.Handle("maple", func(req fake.Request) fake.Reply {
		mu.Lock()
		n++
		first := n == 1
		mu.Unlock()
		if first {
			<-release
			return fake.Text("Draft answer.")
		}
		return fake.Text("Final, after: " + req.LastUser())
	})
	r.llm.Script("main",
		fake.Tool("agent", map[string]any{"name": "advisor", "description": "check", "task": "Review the plan"}),
		fake.Tool("jobs", map[string]any{"action": "send", "id": "advisor-1", "message": "Focus on the migration."}),
		fake.Text("Sent."),
		fake.Text("Relayed."),
	)
	r.turn("ask the advisor")
	if res := r.lastResult(); !strings.Contains(res.Text, "next step") {
		t.Fatalf("send result %q", res.Text)
	}
	close(release)
	r.waitFor(client.AgentEnd, 1)
	deadline := time.Now().Add(10 * time.Second)
	for len(r.llm.Requests("main")) < 4 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	r.eng.Wait()
	reqs := r.llm.Requests("main")
	if len(reqs) != 4 || !strings.Contains(reqs[3].LastUser(), "Final, after: <waffle>Waffle, which gave you this task, adds:\nFocus on the migration.") {
		t.Fatalf("%d requests; last %q", len(reqs), reqs[len(reqs)-1].LastUser())
	}
}

func TestStopAgent(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("maple", fake.Reply{Hang: true})
	r.llm.Script("main",
		fake.Tool("agent", map[string]any{"name": "advisor", "description": "check", "task": "Think forever"}),
		fake.Tool("jobs", map[string]any{"action": "stop", "id": "advisor-1"}),
		fake.Text("Stopped it."),
	)
	r.turn("ask then stop")
	if res := r.lastResult(); !strings.Contains(res.Text, "Stopped advisor-1") {
		t.Fatalf("stop result %q", res.Text)
	}
	r.waitFor(client.AgentEnd, 1)
	r.eng.Wait()
	if n := len(r.llm.Requests("main")); n != 3 {
		t.Errorf("a stopped agent must not report back: %d main requests", n)
	}
	if jobs := r.eng.Jobs(); len(jobs) != 1 || jobs[0].State != tool.Stopped {
		t.Errorf("jobs %+v", jobs)
	}
}

func TestStopBackgroundCommand(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Handle("judge", fake.Allow)
	r.llm.Script("main",
		fake.Tool("bash", map[string]any{"command": "sleep 30", "background": true}),
		fake.Tool("jobs", map[string]any{"action": "list"}),
		fake.Tool("jobs", map[string]any{"action": "stop", "id": "bg1"}),
		fake.Text("Stopped."),
	)
	r.turn("start and stop")
	reqs := r.llm.Requests("main")
	var list string
	for _, v := range reqs[2].Results() {
		list = v
	}
	if !strings.Contains(list, "bg1 · command · running") || !strings.Contains(list, "sleep 30") {
		t.Errorf("list %q", list)
	}
	if res := r.lastResult(); !strings.Contains(res.Text, "Stopped bg1") {
		t.Fatalf("stop result %q", res.Text)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		jobs := r.eng.Jobs()
		if len(jobs) == 1 && jobs[0].State == tool.Stopped && strings.Contains(jobs[0].Detail, "killed") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("jobs %+v", jobs)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(r.events(client.BackgroundDone)) != 0 {
		t.Error("a stopped command must not report back")
	}
}

func TestRecallReadsWithoutTheJudge(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Handle("judge", fake.Block("never asked"))
	if _, err := r.eng.Memory().Remember("project", "The cache lives in redis"); err != nil {
		t.Fatal(err)
	}
	r.llm.Script("main", fake.Tool("recall", map[string]any{"query": "cache redis"}), fake.Text("It is redis."))
	r.turn("where was the cache?")
	if res := r.lastResult(); res.IsError || !strings.Contains(res.Text, "The cache lives in redis") {
		t.Fatalf("recall result %q", res.Text)
	}
	if n := len(r.llm.Requests("judge")); n != 0 {
		t.Errorf("recall only reads, but the judge saw %d calls", n)
	}
}
