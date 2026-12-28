package turn_test

import (
	"strings"
	"testing"

	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/fake"
	"github.com/minimagate/waffle/internal/session"
)

func TestUnfinishedReplyCarriesOn(t *testing.T) {
	for name, c := range map[string]struct {
		reply fake.Reply
		note  string
	}{
		"only reasoning": {fake.Reply{Reasoning: "Delete 184, 273, 185, 167."}, "no text and no tool call"},
		"nothing":        {fake.Reply{}, "no text and no tool call"},
		"blank text":     {fake.Reply{Text: "\n\n"}, "no text and no tool call"},
		"lost call":      {fake.Reply{Text: "Deleting now.", Finish: "tool_calls"}, "never arrived"},
		"nameless call":  {fake.Reply{Text: "Deleting now.", Calls: []fake.Call{{Args: map[string]any{"path": "a.txt"}}}, Finish: "stop"}, "never arrived"},
		"output limit":   {fake.Reply{Text: "The first half", Finish: "length"}, "cut off at the output limit"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, setup{files: map[string]string{"a.txt": "alpha"}})
			r.llm.Script("main", c.reply, fake.Tool("read", map[string]any{"path": "a.txt"}), c.reply, fake.Text("All done."))
			if ev := r.turn("go"); ev.End != client.EndDone {
				t.Fatalf("end %q", ev.End)
			}
			if got := r.llm.Requests("main")[1].LastUser(); !strings.Contains(got, c.note) {
				t.Errorf("note %q, want %q", got, c.note)
			}
			msgs := r.sess.Messages()
			if last := msgs[len(msgs)-1]; last.Text() != "All done." || last.Finish != "stop" {
				t.Errorf("last message %+v", last)
			}
			r.noPending()
		})
	}
}

func TestUnfinishedTwiceStopsWithAnError(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main", fake.Reply{Reasoning: "Hmm."}, fake.Reply{Reasoning: "Hmm."})
	r.send("go")
	ev := r.end()
	if ev.End != client.EndError || !strings.Contains(ev.Err.Error(), "without an answer or a tool call") {
		t.Fatalf("end %q %v", ev.End, ev.Err)
	}
	if got := r.sess.LastMarker(session.MarkError, ""); got != ev.Err.Error() {
		t.Errorf("logged %q, want %q", got, ev.Err)
	}
	r.noPending()
}

func TestContentFilterIsNotDone(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main", fake.Reply{Finish: "content_filter"})
	r.send("go")
	if ev := r.end(); ev.End != client.EndError || !strings.Contains(ev.Err.Error(), "filter") {
		t.Fatalf("end %q %v", ev.End, ev.Err)
	}
}

func TestDroppedStreamIsTriedAgain(t *testing.T) {
	r := newRig(t, setup{files: map[string]string{"a.txt": "alpha"}})
	call := []fake.Call{{Name: "read", Args: map[string]any{"path": "a.txt"}}}
	r.llm.Script("main", fake.Reply{Text: "Reading", Calls: call, Cut: true}, fake.Reply{Text: "Reading.", Calls: call}, fake.Text("It says alpha."))
	if ev := r.turn("go"); ev.End != client.EndDone {
		t.Fatalf("end %q", ev.End)
	}
	if n := len(r.events(client.ToolStart)); n != 1 {
		t.Errorf("the call ran %d times", n)
	}
	if n := len(r.events(client.Retrying)); n != 1 {
		t.Errorf("%d retry events", n)
	}
	if n := len(r.sess.Messages()); n != 4 {
		t.Errorf("%d messages; the dropped reply must not be kept", n)
	}
	r.noPending()
}

func TestDroppedStreamGivesUp(t *testing.T) {
	r := newRig(t, setup{})
	r.llm.Script("main", fake.Reply{Text: "a", Cut: true}, fake.Reply{Text: "b", Cut: true}, fake.Reply{Text: "c", Cut: true})
	r.send("go")
	if ev := r.end(); ev.End != client.EndError || !strings.Contains(ev.Err.Error(), "stopped before it finished") {
		t.Fatalf("end %q %v", ev.End, ev.Err)
	}
	r.noPending()
}

func TestSubagentCarriesOnAfterAnEmptyReply(t *testing.T) {
	r := newRig(t, setup{headless: true})
	r.llm.Script("maple", fake.Reply{Reasoning: "I know."}, fake.Text("Use a queue."))
	r.llm.Script("main", fake.Tool("agent", map[string]any{"name": "advisor", "description": "d", "task": "advise"}), fake.Text("ok"))
	r.turn("ask")
	if res := r.lastResult(); res.IsError || !strings.Contains(res.Text, "Use a queue.") {
		t.Errorf("result %+v", res)
	}
	r.noPending()
}

func TestSubagentStoppedByTheGuardSaysSo(t *testing.T) {
	r := newRig(t, setup{headless: true, files: map[string]string{
		".waffle/agents/runner.md": "---\nname: runner\ndescription: runs\nmodel: maple\n---\nGo.\n",
	}})
	r.llm.Handle("judge", func(fake.Request) fake.Reply {
		return fake.Text(`{"decision":"block","reason":"no"}`)
	})
	push := fake.Reply{Text: "Pushing.", Calls: []fake.Call{{Name: "bash", Args: map[string]any{"command": "git push --force"}}}}
	r.llm.Script("maple", push, push, push)
	r.llm.Script("main", fake.Tool("agent", map[string]any{"name": "runner", "description": "d", "task": "push"}), fake.Text("ok"))
	r.turn("go")
	if res := r.lastResult(); !res.IsError || !strings.Contains(res.Text, "guard blocked too many") {
		t.Errorf("result %+v", res)
	}
	r.noPending()
}
