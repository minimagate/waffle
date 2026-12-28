package client

import (
	"bufio"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type fakeCore struct{ events chan Event }

func (f *fakeCore) Submit(Input)         {}
func (f *fakeCore) Events() <-chan Event { return f.events }

func TestStreamPrintsOneJSONLinePerEvent(t *testing.T) {
	f := &fakeCore{events: make(chan Event, 8)}
	f.events <- Event{Kind: TurnStart, Text: "hi"}
	f.events <- Event{Kind: TextDelta, Text: "Looking."}
	f.events <- Event{Kind: ToolStart, Call: &Call{ID: "c1", Name: "bash", Args: json.RawMessage(`{"command":"ls"}`)}}
	f.events <- Event{Kind: ToolEnd, Call: &Call{ID: "c1", Name: "bash"}, Result: &Result{Content: "a.go", By: "judge"}}
	f.events <- Event{Kind: TextDelta, Text: "One file."}
	f.events <- Event{Kind: TurnEnd, End: EndError, Err: errors.New("boom")}
	var out strings.Builder
	code, text := Stream(f, Input{}, &out)
	if code != 1 || text != "One file." {
		t.Fatalf("got %d, %q", code, text)
	}
	var types []string
	sc := bufio.NewScanner(strings.NewReader(out.String()))
	for sc.Scan() {
		var w map[string]any
		if err := json.Unmarshal(sc.Bytes(), &w); err != nil {
			t.Fatalf("line %q: %v", sc.Text(), err)
		}
		types = append(types, w["type"].(string))
		if w["type"] == "tool.start" && w["call"].(map[string]any)["args"].(map[string]any)["command"] != "ls" {
			t.Fatalf("args lost: %v", w)
		}
		if w["type"] == "turn.end" && w["error"] != "boom" {
			t.Fatalf("error lost: %v", w)
		}
	}
	if strings.Join(types, " ") != "turn.start text.delta tool.start tool.end text.delta turn.end" {
		t.Fatalf("got %v", types)
	}
}

func TestRetryDropsTheHalfReply(t *testing.T) {
	core := func() *fakeCore {
		f := &fakeCore{events: make(chan Event, 4)}
		f.events <- Event{Kind: TextDelta, Text: "Half"}
		f.events <- Event{Kind: Retrying, Text: "trying again"}
		f.events <- Event{Kind: TextDelta, Text: "Whole."}
		f.events <- Event{Kind: TurnEnd, End: EndDone}
		return f
	}
	var out, errOut strings.Builder
	if code, text := Stream(core(), Input{}, &out); code != 0 || text != "Whole." {
		t.Errorf("stream: %d %q", code, text)
	}
	out.Reset()
	if code := Headless(core(), Input{}, &out, &errOut, false); code != 0 || strings.TrimSpace(out.String()) != "Whole." || !strings.Contains(errOut.String(), "trying again") {
		t.Errorf("headless: %d %q %q", code, out.String(), errOut.String())
	}
}
