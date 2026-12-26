package tui

import (
	"encoding/json"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/minimagate/waffle/internal/client"
	wm "github.com/minimagate/waffle/internal/model"
)

func statusModel() *model {
	return &model{live: liveTurn{tools: map[string]*client.Call{}, agents: map[string]*liveAgent{}}, titles: map[string]string{}}
}

func TestProgramStatusSaysWhatIsRunning(t *testing.T) {
	m := statusModel()
	m.live.working = true
	if st := m.programStatus(); st.State != tea.ProgramStateWorking || st.Message != "Thinking" || st.App != "waffle" {
		t.Fatalf("got %+v, want working and thinking", st)
	}
	m.live.todo = "Wire the tab title"
	if st := m.programStatus(); st.Message != "Wire the tab title" {
		t.Fatalf("got %q, want the active todo", st.Message)
	}
	args, _ := json.Marshal(map[string]string{"command": "go test\n./..."})
	m.live.tools["c1"] = &client.Call{ID: "c1", Name: "bash", Args: args}
	m.live.order = []string{"c1"}
	if st := m.programStatus(); st.Message != "Run go test ./..." {
		t.Fatalf("got %q, want the running command on one line", st.Message)
	}
}

func TestProgramStatusAfterTheTurn(t *testing.T) {
	m := statusModel()
	m.term.ended, m.term.said = tea.ProgramStateDone, "The tests pass"
	if st := m.programStatus(); st.State != tea.ProgramStateDone || st.Message != "The tests pass" {
		t.Fatalf("got %+v, want done with the reply", st)
	}
	m.seen()
	if st := m.programStatus(); st.State != tea.ProgramStateIdle || st.Message != "" {
		t.Fatalf("got %+v, want idle once seen", st)
	}
	m.live.blocked, m.term.block = true, "Blocked Run(rm -rf /): destroys data"
	if st := m.programStatus(); st.State != tea.ProgramStateBlocked || st.Kind != tea.ProgramStatusKindPermission {
		t.Fatalf("got %+v, want blocked on permission", st)
	}
}

func TestLastSaidTakesTheReplysFirstLine(t *testing.T) {
	msgs := []wm.Message{
		{Role: wm.Assistant, Blocks: []wm.Block{{Type: wm.Text, Text: "**Fixed** the `login` redirect.\n\nDetails follow."}}},
		{Role: wm.User, Blocks: []wm.Block{{Type: wm.Text, Text: "thanks"}}},
	}
	if got, asks := lastSaid(msgs); got != "Fixed the login redirect." || asks {
		t.Fatalf("got %q, %v", got, asks)
	}
	if got, asks := lastSaid(nil); got != "Done" || asks {
		t.Fatalf("got %q, %v, want Done", got, asks)
	}
}

func TestAReplyEndingInAQuestionWaitsOnTheUser(t *testing.T) {
	msgs := []wm.Message{{Role: wm.Assistant, Blocks: []wm.Block{{Type: wm.Text, Text: "Both fixes are in.\n\nThe tests pass. Should I **ship** it?"}}}}
	got, asks := lastSaid(msgs)
	if !asks || got != "Should I ship it?" {
		t.Fatalf("got %q, %v, want the question", got, asks)
	}
	m := statusModel()
	m.term.said, m.term.asks = got, true
	if st := m.programStatus(); st.State != tea.ProgramStateBlocked || st.Kind != tea.ProgramStatusKindQuestion || st.Message != "Should I ship it?" {
		t.Fatalf("got %+v, want blocked on a question", st)
	}
	m.seen()
	if st := m.programStatus(); st.State != tea.ProgramStateIdle {
		t.Fatalf("got %+v, want idle once seen", st)
	}
}

func TestAgentRecordIsAValidChildID(t *testing.T) {
	cases := map[string]string{
		"20261226-221541-b1f977": "agent/20261226-221541-b1f977",
		"a b/c":                  "agent/a-b-c",
		"":                       "agent/agent",
		"0123456789abcdefghijklmnopqrstuvwxyzXYZ": "agent/789abcdefghijklmnopqrstuvwxyzXYZ",
	}
	for in, want := range cases {
		if got := agentRecord(in); got != want {
			t.Errorf("agentRecord(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestProgramStatusErrorOverridesBlockedAndHookDoesNotSetBlocked(t *testing.T) {
	m := statusModel()
	m.focused = true
	m.live.blocked, m.term.block = true, "Blocked Run(x)"
	m.term.ended, m.term.said = tea.ProgramStateError, "boom"
	if st := m.programStatus(); st.State != tea.ProgramStateError || st.Message != "boom" {
		t.Fatalf("got %+v, want error", st)
	}
	m.onEvent(client.Event{Kind: client.TurnEnd, End: client.EndCancelled})
	if m.live.blocked || m.programStatus().State != tea.ProgramStateIdle {
		t.Fatalf("cancelled turn left blocked state: %+v", m.programStatus())
	}
	m.onEvent(client.Event{Kind: client.CallBlocked, Call: &client.Call{ID: "c1", Name: "bash"}, Reason: "no", Result: &client.Result{By: "hook"}})
	if m.live.blocked {
		t.Fatal("hook block must not set guard blocked state")
	}
}
