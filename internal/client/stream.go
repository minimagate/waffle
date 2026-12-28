package client

import (
	"encoding/json"
	"io"
	"strings"
)

type wireCall struct {
	ID   string          `json:"id"`
	Name string          `json:"name"`
	Args json.RawMessage `json:"args,omitempty"`
}

type wireResult struct {
	Content string `json:"content"`
	IsError bool   `json:"is_error,omitempty"`
	Diff    string `json:"diff,omitempty"`
	By      string `json:"by,omitempty"`
}

type wireEvent struct {
	Type   Kind        `json:"type"`
	Agent  string      `json:"agent,omitempty"`
	Child  string      `json:"child,omitempty"`
	Title  string      `json:"title,omitempty"`
	Text   string      `json:"text,omitempty"`
	Call   *wireCall   `json:"call,omitempty"`
	Result *wireResult `json:"result,omitempty"`
	Reason string      `json:"reason,omitempty"`
	End    string      `json:"end,omitempty"`
	Error  string      `json:"error,omitempty"`
}

func wire(ev Event) wireEvent {
	w := wireEvent{Type: ev.Kind, Agent: ev.Agent, Child: ev.Child, Title: ev.Title, Text: ev.Text, Reason: ev.Reason, End: ev.End}
	if ev.Call != nil {
		w.Call = &wireCall{ID: ev.Call.ID, Name: ev.Call.Name}
		if json.Valid(ev.Call.Args) {
			w.Call.Args = ev.Call.Args
		}
	}
	if ev.Result != nil {
		w.Result = &wireResult{Content: ev.Result.Content, IsError: ev.Result.IsError, Diff: ev.Result.Diff, By: ev.Result.By}
	}
	if ev.Err != nil {
		w.Error = ev.Err.Error()
	}
	return w
}

func Stream(core Core, in Input, out io.Writer) (int, string) {
	core.Submit(in)
	enc := json.NewEncoder(out)
	var text strings.Builder
	for ev := range core.Events() {
		_ = enc.Encode(wire(ev))
		switch {
		case ev.Kind == TextDelta && ev.Agent == "":
			text.WriteString(ev.Text)
		case (ev.Kind == ToolStart || ev.Kind == Retrying) && ev.Agent == "":
			text.Reset()
		case ev.Kind == TurnEnd:
			return exitCode(ev.End), strings.TrimSpace(text.String())
		}
	}
	return 1, strings.TrimSpace(text.String())
}

func exitCode(end string) int {
	switch end {
	case EndError:
		return 1
	case EndCancelled:
		return 130
	case EndBlocked:
		return 3
	}
	return 0
}
