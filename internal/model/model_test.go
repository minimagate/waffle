package model

import (
	"encoding/json"
	"testing"
	"time"
)

func TestRepairJSON(t *testing.T) {
	cases := map[string]bool{
		`{"a":1}`:                 true,
		`{"a":"x`:                 true,
		`{"a":[1,2`:               true,
		"```json\n{\"a\":1}\n```": true,
		`{"a":1,}`:                true,
		`not json at all`:         false,
	}
	for in, ok := range cases {
		out, got := RepairJSON(in)
		if got != ok {
			t.Errorf("%q: ok=%v want %v", in, got, ok)
		}
		if got && !json.Valid(out) {
			t.Errorf("%q: repaired to invalid %s", in, out)
		}
	}
}

func TestPeakFactor(t *testing.T) {
	f := Facts{PriceIn: 1, PriceOut: 2, Multipliers: []Multiplier{{Days: []string{"mon", "tue", "wed", "thu", "fri"}, Ranges: [][2]string{{"06:00", "10:00"}}, Factor: 2}}}
	peak := time.Date(2026, 12, 21, 7, 0, 0, 0, time.UTC)
	off := time.Date(2026, 12, 26, 7, 0, 0, 0, time.UTC)
	u := Usage{In: 1_000_000, Out: 1_000_000}
	if c := f.Cost(u, peak); c != 6 {
		t.Errorf("peak cost %v, want 6", c)
	}
	if c := f.Cost(u, off); c != 3 {
		t.Errorf("off-peak cost %v, want 3", c)
	}
	u.Cost, u.HasCost = 0.5, true
	if c := f.Cost(u, peak); c != 0.5 {
		t.Errorf("reported cost should win, got %v", c)
	}
}

func TestAccumulatorAndWire(t *testing.T) {
	var a Accumulator
	a.Add(Delta{Reasoning: "think"})
	a.Add(Delta{Text: "hi"})
	a.Add(Delta{Call: &CallDelta{Index: 0, ID: "c1", Name: "bash", Args: `{"command":`}})
	a.Add(Delta{Call: &CallDelta{Index: 0, Args: `"ls"}`}})
	r := a.Reply()
	if len(r.Calls) != 1 || string(r.Calls[0].Args) != `{"command":"ls"}` {
		t.Fatalf("calls %+v", r.Calls)
	}
	m := &Model{Provider: "go", ID: "x", Facts: Facts{ReasoningField: "reasoning_content"}}
	msg := r.Message(m.ProviderTag())
	other := r.Message("other/y")
	w := m.wireMessages(Request{Messages: []Message{UserText("q"), msg, {Role: User, Blocks: []Block{{Type: ToolResult, CallID: "c1", Text: "out"}}}, other}})
	if len(w) != 4 || w[1].ReasoningContent != "think" || w[2].Role != "tool" || w[3].ReasoningContent != "" {
		b, _ := json.Marshal(w)
		t.Fatalf("wire %s", b)
	}
}
