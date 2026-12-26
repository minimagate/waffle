package tui

import (
	"encoding/json"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/michelangelogubinelli/waffle/internal/client"
	wm "github.com/michelangelogubinelli/waffle/internal/model"
)

func statusModel() *model {
	return &model{live: liveTurn{tools: map[string]*liveTool{}, agents: map[string]*liveAgent{}}, titles: map[string]string{}}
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
	m.live.tools["c1"] = &liveTool{call: &client.Call{ID: "c1", Name: "bash", Args: args}}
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
	if got := lastSaid(msgs); got != "Fixed the login redirect." {
		t.Fatalf("got %q", got)
	}
	if got := lastSaid(nil); got != "Done" {
		t.Fatalf("got %q, want Done", got)
	}
}
