package turn_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/fake"
	"github.com/minimagate/waffle/internal/guard"
	"github.com/minimagate/waffle/internal/model"
)

func TestPlainReply(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main", fake.Reply{Text: "Hello there.", Reasoning: "The user greets me."})
	ev := r.turn("hi")
	if ev.End != client.EndDone {
		t.Fatalf("end %q", ev.End)
	}
	msgs := r.sess.Messages()
	if len(msgs) != 2 || msgs[1].Text() != "Hello there." {
		t.Fatalf("messages %+v", msgs)
	}
	req := r.llm.Requests("main")[0]
	if !strings.Contains(req.System(), r.dir) || !strings.HasSuffix(req.LastUser(), "</waffle>\n\nhi") {
		t.Errorf("request: system mentions cwd=%v last=%q", strings.Contains(req.System(), r.dir), req.LastUser())
	}
	if u := r.eng.Usage(); u.In != 100 || u.Out != 10 || u.Cost <= 0 {
		t.Errorf("usage %+v", u)
	}
	r.noPending()
}

func TestWriteReadEditLoop(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main",
		fake.Tool("write", map[string]any{"path": "notes.txt", "content": "alpha\nbeta\n"}),
		fake.Tool("edit", map[string]any{"path": "notes.txt", "old_string": "beta", "new_string": "gamma"}),
		fake.Tool("read", map[string]any{"path": "notes.txt"}),
		fake.Text("Done."),
	)
	r.turn("make notes")
	if got := r.read("notes.txt"); got != "alpha\ngamma\n" {
		t.Fatalf("file %q", got)
	}
	reqs := r.llm.Requests("main")
	if len(reqs) != 4 {
		t.Fatalf("%d requests", len(reqs))
	}
	for i, want := range []string{"Created", "Edited", "gamma"} {
		var res string
		for _, v := range reqs[i+1].Results() {
			res = v
		}
		if !strings.Contains(res, want) {
			t.Errorf("step %d result %q, want %q", i, res, want)
		}
	}
	if n := len(r.events(client.ToolEnd)); n != 3 {
		t.Errorf("%d tool ends", n)
	}
	r.noPending()
}

func TestParallelReadsKeepOrder(t *testing.T) {
	r := newRig(t, setup{files: map[string]string{"a.txt": "A", "b.txt": "B"}})
	r.llm.Script("main",
		fake.Reply{Calls: []fake.Call{
			{ID: "c1", Name: "read", Args: map[string]any{"path": "a.txt"}},
			{ID: "c2", Name: "read", Args: map[string]any{"path": "b.txt"}},
			{ID: "c3", Name: "grep", Args: map[string]any{"pattern": "B"}},
		}},
		fake.Text("ok"),
	)
	r.turn("read both")
	res := r.llm.Requests("main")[1].Results()
	if !strings.Contains(res["c1"], "A") || !strings.Contains(res["c2"], "B") || !strings.Contains(res["c3"], "b.txt") {
		t.Fatalf("results %v", res)
	}
	var ids []string
	for _, b := range r.results() {
		ids = append(ids, b.CallID)
	}
	if strings.Join(ids, ",") != "c1,c2,c3" {
		t.Errorf("order %v", ids)
	}
}

func TestBadCalls(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main",
		fake.Reply{Calls: []fake.Call{{ID: "x1", Name: "nope", Args: map[string]any{}}, {ID: "x2", Name: "read", Raw: `{"path": "a.txt", "offset": }`}}},
		fake.Text("sorry"),
	)
	r.turn("go")
	res := r.llm.Requests("main")[1].Results()
	if !strings.Contains(res["x1"], `No tool named "nope"`) {
		t.Errorf("unknown tool: %q", res["x1"])
	}
	if !strings.Contains(res["x2"], "not valid JSON") {
		t.Errorf("bad json: %q", res["x2"])
	}
}

func TestBashRunsAndKeepsCwd(t *testing.T) {
	r := newRig(t, setup{files: map[string]string{"sub/x.txt": "x"}})
	r.llm.Handle("judge", fake.Allow)
	r.llm.Script("main",
		fake.Tool("bash", map[string]any{"command": "cd sub && touch made.txt"}),
		fake.Tool("bash", map[string]any{"command": "ls"}),
		fake.Text("done"),
	)
	r.turn("go")
	if _, err := os.Stat(r.path("sub/made.txt")); err != nil {
		t.Fatal(err)
	}
	if res := r.lastResult(); !strings.Contains(res.Text, "made.txt") || !strings.Contains(res.Text, "x.txt") {
		t.Errorf("ls ran in %q", res.Text)
	}
	if n := len(r.llm.Requests("judge")); n != 2 {
		t.Errorf("judge asked %d times, want 2 (every command is judged)", n)
	}
}

func TestGuardBlocksAndHandsOver(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Handle("judge", fake.Block("not asked"))
	for i := 0; i < 3; i++ {
		r.llm.Script("main", fake.Tool("bash", map[string]any{"command": "make deploy"}))
	}
	ev := r.turn("tidy up")
	if ev.End != client.EndBlocked {
		t.Fatalf("end %q", ev.End)
	}
	if n := len(r.events(client.CallBlocked)); n != 3 {
		t.Errorf("%d blocked events", n)
	}
	res := r.lastResult()
	if !res.IsError || !strings.Contains(res.Text, "not asked") || !strings.Contains(res.Text, "The user can allow it") {
		t.Errorf("result %q", res.Text)
	}
	call, ok := r.eng.LastBlocked()
	if !ok || call.Command() != "make deploy" {
		t.Errorf("last blocked %+v", call)
	}
	r.noPending()
}

func TestDenyRuleSkipsJudge(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main", fake.Tool("bash", map[string]any{"command": "git push --force origin main"}), fake.Text("ok"))
	r.turn("push")
	if res := r.lastResult(); !strings.Contains(res.Text, "deny rule") {
		t.Errorf("result %q", res.Text)
	}
	if n := len(r.llm.Requests("judge")); n != 0 {
		t.Errorf("judge asked %d times", n)
	}
}

func TestOverrideRunsBlockedCall(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Handle("judge", fake.Block("no"))
	r.llm.Script("main", fake.Tool("bash", map[string]any{"command": "echo hi > out.txt"}), fake.Text("blocked, over to you"))
	r.turn("write out.txt with a shell command")
	r.llm.Script("main", fake.Text("thanks"))
	if err := r.eng.Override(false); err != nil {
		t.Fatal(err)
	}
	r.end()
	if got := r.read("out.txt"); got != "hi\n" {
		t.Errorf("out.txt %q", got)
	}
	if last := r.llm.Requests("main"); !strings.Contains(last[len(last)-1].LastUser(), "overrode the guard") {
		t.Errorf("last user message %q", last[len(last)-1].LastUser())
	}
	if err := r.eng.Override(false); err == nil {
		t.Error("second override should fail")
	}
}

func TestPlanModeBlocksWrites(t *testing.T) {
	r := newRig(t, setup{})
	r.eng.SetMode(guard.Plan)
	r.llm.Script("main", fake.Tool("write", map[string]any{"path": "a.txt", "content": "x"}), fake.Text("here is the plan"))
	r.turn("plan it")
	if _, err := os.Stat(r.path("a.txt")); err == nil {
		t.Fatal("plan mode wrote a file")
	}
	if !strings.Contains(r.llm.Requests("main")[0].Last().Text(), "Plan mode is on") {
		t.Error("plan mode note missing")
	}
	reqs := r.llm.Requests("main")
	allText := func(q fake.Request) string {
		var b strings.Builder
		for _, m := range q.Messages {
			b.WriteString(m.Text())
		}
		return b.String()
	}
	if strings.Count(allText(reqs[len(reqs)-1]), "Plan mode is on") != 1 {
		t.Error("the note joins the history once and stays")
	}
	r.eng.SetMode(guard.Auto)
	r.llm.Script("main", fake.Text("building"))
	r.turn("go")
	reqs = r.llm.Requests("main")
	if !strings.Contains(reqs[len(reqs)-1].LastUser(), "Plan mode is off") {
		t.Error("leaving plan mode is told")
	}
	r.llm.Script("main", fake.Text("more"))
	r.turn("again")
	reqs = r.llm.Requests("main")
	if strings.Contains(reqs[len(reqs)-1].LastUser(), "Plan mode") {
		t.Error("told once")
	}
}

func TestWriteOutsideRepoGoesToJudge(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Handle("judge", fake.Block("outside the repo"))
	out := t.TempDir() + "/x.txt"
	r.llm.Script("main", fake.Tool("write", map[string]any{"path": out, "content": "x"}), fake.Text("ok"))
	r.turn("go")
	if _, err := os.Stat(out); err == nil {
		t.Fatal("wrote outside the repo")
	}
	if len(r.llm.Requests("judge")) == 0 {
		t.Error("judge not asked")
	}
}

func TestWriteToScratchIsAllowed(t *testing.T) {
	r := newRig(t, setup{})
	p := r.eng.Scratch() + "/try.go"
	r.llm.Script("main", fake.Tool("write", map[string]any{"path": p, "content": "package x"}), fake.Text("ok"))
	r.turn("go")
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
}

func TestEditNeedsFreshRead(t *testing.T) {
	r := newRig(t, setup{files: map[string]string{"a.txt": "one"}})
	r.llm.Script("main",
		fake.Tool("edit", map[string]any{"path": "a.txt", "old_string": "one", "new_string": "two"}),
		fake.Text("ok"),
	)
	r.turn("go")
	if res := r.lastResult(); !res.IsError || !strings.Contains(res.Text, "read it first") {
		t.Errorf("result %q", res.Text)
	}
	if r.read("a.txt") != "one" {
		t.Error("edited without reading")
	}
}

func TestSteeringJoinsTheTurn(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main",
		fake.Reply{Calls: []fake.Call{{Name: "bash", Args: map[string]any{"command": "sleep 0.3; echo slow"}}}},
		fake.Text("ok, also blue"),
	)
	r.llm.Handle("judge", fake.Allow)
	r.send("do the slow thing")
	r.waitFor(client.ToolStart, 1)
	r.send("make it blue")
	r.end()
	reqs := r.llm.Requests("main")
	if len(reqs) != 2 {
		t.Fatalf("%d requests", len(reqs))
	}
	if !strings.Contains(reqs[1].LastUser(), "make it blue") {
		t.Errorf("steering not sent: %q", reqs[1].LastUser())
	}
	if n := len(r.events(client.Steered)); n != 1 {
		t.Errorf("%d steered events", n)
	}
}

func TestFollowUpRunsAfter(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main", fake.Reply{Text: "first", Delay: 200 * time.Millisecond}, fake.Text("second"))
	r.send("one")
	r.eng.FollowUp(client.Parse("two", r.dir))
	if a, b := r.end(), r.end(); a.End != client.EndDone || b.End != client.EndDone {
		t.Fatalf("ends %q %q", a.End, b.End)
	}
	reqs := r.llm.Requests("main")
	if len(reqs) != 2 || reqs[1].LastUser() != "two" {
		t.Fatalf("requests %d", len(reqs))
	}
}

func TestCancelKeepsPartialTextAndReturnsQueue(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main", fake.Reply{Text: "I started", Hang: true})
	r.send("long task")
	r.waitFor(client.TextDelta, 1)
	r.eng.FollowUp(client.Parse("later", r.dir))
	back := r.eng.Cancel()
	if ev := r.end(); ev.End != client.EndCancelled {
		t.Fatalf("end %q", ev.End)
	}
	if strings.Join(back, "|") != "later" {
		t.Errorf("back %v", back)
	}
	msgs := r.sess.Messages()
	if last := msgs[len(msgs)-1]; last.Role != model.Assistant || !strings.HasPrefix(last.Text(), "I st") {
		t.Errorf("last %+v", last)
	}
	r.llm.Script("main", fake.Text("resumed"))
	r.turn("go on")
}

func TestCancelDuringToolKeepsHistoryValid(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Handle("judge", fake.Allow)
	r.llm.Script("main", fake.Reply{Calls: []fake.Call{
		{ID: "s1", Name: "bash", Args: map[string]any{"command": "sleep 5"}},
		{ID: "s2", Name: "bash", Args: map[string]any{"command": "echo never"}},
	}})
	r.send("sleep")
	r.waitFor(client.ToolStart, 1)
	time.Sleep(100 * time.Millisecond)
	start := time.Now()
	r.eng.Cancel()
	if ev := r.end(); ev.End != client.EndCancelled {
		t.Fatalf("end %q", ev.End)
	}
	if time.Since(start) > 3*time.Second {
		t.Errorf("cancel took %s", time.Since(start))
	}
	r.llm.Script("main", fake.Text("ok"))
	r.turn("next")
	res := r.llm.Requests("main")[1]
	var tools int
	for _, m := range res.Messages {
		if m.Role == "tool" {
			tools++
		}
	}
	if tools != 2 {
		t.Errorf("history has %d tool results for 2 calls", tools)
	}
}

func TestStreamErrorEndsTurn(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main", fake.Reply{Text: "par", Error: "overloaded"})
	r.send("go")
	ev := r.end()
	if ev.End != client.EndError || !strings.Contains(ev.Err.Error(), "overloaded") {
		t.Fatalf("end %q err %v", ev.End, ev.Err)
	}
}

func TestRetriesServerErrors(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main", fake.Reply{Status: 503}, fake.Text("fine"))
	if ev := r.turn("go"); ev.End != client.EndDone {
		t.Fatalf("end %q", ev.End)
	}
}

func TestClientErrorIsNotRetried(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main", fake.Reply{Status: 400})
	r.send("go")
	if ev := r.end(); ev.End != client.EndError {
		t.Fatalf("end %q", ev.End)
	}
	if n := len(r.llm.Requests("main")); n != 1 {
		t.Errorf("%d requests", n)
	}
}

func TestCheckInAfterSilentSteps(t *testing.T) {
	r := newRig(t, setup{files: map[string]string{"a.txt": "a"}})
	for i := 0; i < 3; i++ {
		r.llm.Script("main", fake.Tool("read", map[string]any{"path": "a.txt"}))
	}
	r.llm.Script("main", fake.Text("found it"))
	r.turn("look")
	if last := r.llm.Requests("main")[3]; !strings.Contains(last.LastUser(), "only seen tool calls") {
		t.Errorf("no check-in: %q", last.LastUser())
	}
}

func TestStopHookContinues(t *testing.T) {
	r := newRig(t, setup{hooks: `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"grep -q TODO \"$PWD/state\" 2>/dev/null && { echo 'tests still red' >&2; exit 2; }; exit 0"}]}]}}`})
	_ = os.WriteFile(r.path("state"), []byte("TODO"), 0o644)
	r.llm.Handle("judge", fake.Allow)
	r.llm.Script("main", fake.Text("all done"), fake.Tool("bash", map[string]any{"command": "echo DONE > state"}), fake.Text("now really done"))
	r.turn("finish")
	reqs := r.llm.Requests("main")
	if len(reqs) != 3 || !strings.Contains(reqs[1].LastUser(), "tests still red") {
		t.Fatalf("%d requests; second user %q", len(reqs), reqs[1].LastUser())
	}
}

func TestPreToolUseHookBlocks(t *testing.T) {
	r := newRig(t, setup{hooks: `{"hooks":{"PreToolUse":[{"matcher":"Edit|Write","hooks":[{"type":"command","command":"grep -q '\"file_path\":\"a.txt\"' && echo 'no writes on fridays' >&2 && exit 2"}]}]}}`})
	r.llm.Script("main", fake.Tool("write", map[string]any{"path": "a.txt", "content": "x"}), fake.Text("ok"))
	r.turn("go")
	if _, err := os.Stat(r.path("a.txt")); err == nil {
		t.Fatal("hook did not block")
	}
	if res := r.lastResult(); !strings.Contains(res.Text, "no writes on fridays") {
		t.Errorf("result %q", res.Text)
	}
}

func TestRewindRestoresFiles(t *testing.T) {
	r := newRig(t, setup{files: map[string]string{"keep.txt": "v1"}})
	r.llm.Script("main",
		fake.Tool("read", map[string]any{"path": "keep.txt"}),
		fake.Tool("write", map[string]any{"path": "keep.txt", "content": "v2"}),
		fake.Tool("write", map[string]any{"path": "new.txt", "content": "n"}),
		fake.Text("changed"),
	)
	r.turn("change things")
	rw, err := r.eng.Rewind()
	if err != nil {
		t.Fatal(err)
	}
	if rw.Text != "change things" || len(rw.Restored) != 2 {
		t.Errorf("rewound %+v", rw)
	}
	if r.read("keep.txt") != "v1" {
		t.Error("keep.txt not restored")
	}
	if _, err := os.Stat(r.path("new.txt")); err == nil {
		t.Error("new.txt not removed")
	}
	if n := len(r.sess.Messages()); n != 0 {
		t.Errorf("%d messages after rewind", n)
	}
}

func TestCompactionSummarizes(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main", fake.Reply{Text: "one", In: 170000}, fake.Text("two"), fake.Text("three"))
	r.llm.Script("compact", fake.Text("SUMMARY: the user said one"))
	r.turn("first")
	r.turn("second")
	reqs := r.llm.Requests("main")
	if !strings.Contains(reqs[1].Messages[1].Text(), "SUMMARY") {
		t.Fatalf("second request does not start with the summary: %+v", reqs[1].Messages[1])
	}
	if !strings.Contains(r.llm.Requests("compact")[0].LastUser(), "first") {
		t.Error("compaction did not see the first turn")
	}
	r.turn("third")
	if len(r.llm.Requests("compact")) != 1 {
		t.Error("compacted twice")
	}
}

func TestSubagentHeadless(t *testing.T) {
	r := newRig(t, setup{headless: true, files: map[string]string{"a.txt": "secret sauce"}})
	r.llm.Script("maple",
		fake.Tool("read", map[string]any{"path": "a.txt"}),
		fake.Text("The file says secret sauce."),
	)
	r.llm.Script("main",
		fake.Tool("agent", map[string]any{"name": "advisor", "description": "check", "task": "What is in a.txt?"}),
		fake.Text("The advisor says secret sauce."),
	)
	r.turn("ask the advisor")
	res := r.lastResult()
	if res.Name != "agent" || !strings.Contains(res.Text, "secret sauce") {
		t.Fatalf("agent result %q", res.Text)
	}
	child := r.llm.Requests("maple")
	if len(child) != 2 || strings.Contains(strings.Join(child[0].ToolNames(), ","), "agent") {
		t.Errorf("child tools %v", child[0].ToolNames())
	}
	for _, n := range child[0].ToolNames() {
		if n == "write" || n == "bash" {
			t.Errorf("advisor got %s", n)
		}
	}
}

func TestSubagentBackgroundDelivers(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("maple", fake.Text("Advice: ship it."))
	r.llm.Script("main",
		fake.Tool("agent", map[string]any{"name": "advisor", "description": "check", "task": "Should we ship?"}),
		fake.Text("Asked the advisor."),
		fake.Text("The advisor says ship it."),
	)
	r.turn("ask the advisor")
	deadline := time.Now().Add(10 * time.Second)
	for len(r.llm.Requests("main")) < 3 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	r.eng.Wait()
	reqs := r.llm.Requests("main")
	if len(reqs) != 3 || !strings.Contains(reqs[2].LastUser(), "Advice: ship it.") || !strings.Contains(reqs[2].LastUser(), "The advisor agent (advisor-1) finished.") {
		t.Fatalf("%d requests; last %q", len(reqs), reqs[len(reqs)-1].LastUser())
	}
}

func TestSubagentNameSlipsRecover(t *testing.T) {
	r := newRig(t, setup{headless: true})
	r.llm.Script("maple", fake.Text("Advice: ship it."))
	r.llm.Script("main",
		fake.Tool("agent", map[string]any{"name": "Second Opinion", "description": "check", "task": "Should we ship?"}),
		fake.Tool("agent", map[string]any{"name": "Advisor", "description": "check", "task": "Should we ship?"}),
		fake.Text("Ship it."),
	)
	r.turn("ask the advisor")
	reqs := r.llm.Requests("main")
	var first string
	for _, v := range reqs[1].Results() {
		first = v
	}
	if !strings.Contains(first, `no agent named "Second Opinion"`) || !strings.Contains(first, "- advisor: ") {
		t.Errorf("unknown name result %q", first)
	}
	if res := r.lastResult(); !strings.Contains(res.Text, "ship it") {
		t.Errorf("capitalised name result %q", res.Text)
	}
	if !strings.Contains(reqs[0].System(), "The agents, by the name you pass:\n- advisor: ") {
		t.Error("agent list missing from the prompt")
	}
	for _, n := range r.llm.Requests("maple")[0].ToolNames() {
		if n == "memory" || n == "agent" || n == "recall" {
			t.Errorf("advisor got %s", n)
		}
	}
}

func TestHeadlessPrintsLastText(t *testing.T) {
	r := newRig(t, setup{headless: true, manual: true})
	r.llm.Script("main", fake.Reply{Text: "Looking.", Calls: []fake.Call{{Name: "glob", Args: map[string]any{"pattern": "*"}}}}, fake.Text("Nothing here."))
	var out, errOut strings.Builder
	code := client.Headless(r.eng, client.Parse("look", r.dir), &out, &errOut, false)
	if code != 0 || strings.TrimSpace(out.String()) != "Nothing here." {
		t.Fatalf("code %d out %q err %q", code, out.String(), errOut.String())
	}
}

func TestMemoryTool(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Handle("judge", fake.Allow)
	r.llm.Script("main", fake.Tool("memory", map[string]any{"action": "remember", "scope": "project", "text": "uses tabs"}), fake.Text("noted"))
	r.turn("remember we use tabs")
	if n := len(r.llm.Requests("judge")); n == 0 {
		t.Error("the judge must see memory changes, so a page cannot plant a note")
	}
	if notes := r.eng.Memory().Notes("project"); len(notes) != 1 || !strings.Contains(notes[0], "uses tabs") {
		t.Fatalf("notes %v", notes)
	}
}

func TestPruneClearsOldOutputsFirst(t *testing.T) {
	files := map[string]string{}
	for i := 1; i <= 5; i++ {
		files[fmt.Sprintf("f%d.txt", i)] = strings.Repeat(fmt.Sprintf("file %d has a fairly long line of text\n", i), 250)
	}
	r := newRig(t, setup{files: files})
	for i := 1; i <= 5; i++ {
		in := 1000 * i
		if i == 5 {
			in = 170000
		}
		r.llm.Script("main", fake.Reply{Calls: []fake.Call{{ID: fmt.Sprintf("r%d", i), Name: "read", Args: map[string]any{"path": fmt.Sprintf("f%d.txt", i)}}}, Text: "Reading on.", In: in})
	}
	r.llm.Script("main", fake.Text("All read."))
	r.turn("read the five files")
	last := r.llm.Requests("main")[5]
	got := map[string]string{}
	for _, m := range last.Messages {
		if m.Role == "tool" {
			got[m.ToolCallID] = m.Text()
		}
	}
	for i := 1; i <= 4; i++ {
		if !strings.HasPrefix(got[fmt.Sprintf("r%d", i)], "[Output cleared") || !strings.Contains(got[fmt.Sprintf("r%d", i)], fmt.Sprintf("file %d", i)) {
			t.Errorf("r%d not cleared: %.80q", i, got[fmt.Sprintf("r%d", i)])
		}
	}
	if !strings.Contains(got["r5"], "file 5 has") || strings.HasPrefix(got["r5"], "[Output cleared") {
		t.Errorf("latest output was cleared")
	}
	if strings.Contains(r.read("f1.txt"), "cleared") || !strings.Contains(r.results()[0].Text, "[Output cleared") {
		t.Error("session view should be pruned")
	}
	if len(r.llm.Requests("compact")) != 0 {
		t.Error("pruning should not call the compaction model")
	}
	raw := 0
	for _, e := range r.sess.All() {
		if strings.Contains(string(e.Data), "file 1 has a fairly long line") {
			raw++
		}
	}
	if raw == 0 {
		t.Error("the log lost the original output")
	}
}

func TestSummaryKeepsUserWordsFilesAndChecklist(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main",
		fake.Tool("todo", map[string]any{"items": []map[string]string{{"text": "write the parser", "status": "active"}, {"text": "test it", "status": "pending"}}}),
		fake.Tool("write", map[string]any{"path": "parser.go", "content": "package parser\n" + strings.Repeat("// parser line\n", 1400)}),
		fake.Reply{Calls: []fake.Call{{ID: "last", Name: "read", Args: map[string]any{"path": "parser.go"}}}, In: 170000},
		fake.Text("Parser written."),
	)
	r.llm.Script("compact", fake.Text("Goal: a parser. State: parser.go exists."))
	r.turn("Build the parser. Keep it in parser.go, no dependencies.")
	reqs := r.llm.Requests("main")
	last := reqs[len(reqs)-1]
	summary := last.Messages[1].Text()
	for _, want := range []string{"Goal: a parser", "Build the parser. Keep it in parser.go, no dependencies.", "Files changed so far: parser.go", "[active] write the parser", "[pending] test it"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary misses %q:\n%s", want, summary)
		}
	}
	if m := last.Messages[2]; m.Role != "assistant" || len(m.ToolCalls) != 1 || m.ToolCalls[0].ID != "last" {
		t.Errorf("the tail should start at the last call: %+v", m)
	}
	if res := last.Results(); !strings.Contains(res["last"], "package parser") {
		t.Errorf("latest result lost: %v", res)
	}
	input := r.llm.Requests("compact")[0].LastUser()
	if !strings.Contains(input, "[call] write") || strings.Contains(input, `"id":"last"`) {
		t.Errorf("compaction input:\n%s", input)
	}
}

func TestRecap(t *testing.T) {
	r := newRig(t, setup{})
	if text, err := r.eng.Recap(context.Background()); err != nil || text != "" {
		t.Fatalf("empty session recap %q %v", text, err)
	}
	r.llm.Script("main", fake.Text("Renamed the flag to --dry-run in cli.go."))
	r.turn("rename the flag to --dry-run")
	r.llm.Script("butter", fake.Text("  You were renaming the CLI flag, and it's done. Next, update the docs.  "))
	text, err := r.eng.Recap(context.Background())
	if err != nil || !strings.HasPrefix(text, "You were renaming") || strings.HasSuffix(text, " ") {
		t.Fatalf("recap %q %v", text, err)
	}
	in := r.llm.Requests("butter")[0]
	if !strings.Contains(in.LastUser(), "[user] rename the flag to --dry-run") || !strings.Contains(in.System(), `Start with "You were"`) {
		t.Errorf("recap request:\n%s", in.LastUser())
	}
	if n := len(r.sess.Messages()); n != 2 {
		t.Errorf("recap changed the session: %d messages", n)
	}
}
