package model

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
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

func sse(t *testing.T, lines ...string) *Model {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, l := range lines {
			fmt.Fprintf(w, "data: %s\n\n", l)
		}
	}))
	t.Cleanup(srv.Close)
	return &Model{Slug: "test/m", ID: "m", BaseURL: srv.URL}
}

func TestStreamEndings(t *testing.T) {
	ctx := context.Background()
	if _, err := sse(t, `{"choices":[{"delta":{"content":"Hel"}}]}`, `{"error":"upstream overloaded"}`).Complete(ctx, Request{}); err == nil || !strings.Contains(err.Error(), "overloaded") {
		t.Errorf("string error: %v", err)
	}
	if _, err := sse(t, `{"choices":[{"delta":{"content":"Hel"}}]}`).Complete(ctx, Request{}); !errors.Is(err, errCut) {
		t.Errorf("cut stream: %v", err)
	}
	if r, err := sse(t, `{"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`).Complete(ctx, Request{}); err != nil || r.Text != "ok" {
		t.Errorf("finish without [DONE]: %q %v", r.Text, err)
	}
	r, err := sse(t,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"read","arguments":"{\"path\":\"x\"}"}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"b","function":{"name":"grep","arguments":"{\"pattern\":\"y\"}"}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":1,"id":"c","function":{"name":"write","arguments":"{\"path\":\"main.go\",\"content\":\"package main\\n\\nfunc main() {"}}]},"finish_reason":"length"}]}`,
		`[DONE]`).Complete(ctx, Request{})
	if err != nil || len(r.Calls) != 3 {
		t.Fatalf("calls %+v %v", r.Calls, err)
	}
	if r.Calls[0].Name != "read" || r.Calls[1].Name != "grep" || r.Calls[0].IsError || r.Calls[1].IsError {
		t.Errorf("a reused index must start a new call: %+v", r.Calls[:2])
	}
	if !r.Calls[2].IsError || !strings.Contains(r.Calls[2].Text, "output limit") {
		t.Errorf("a call cut by the output limit must not run: %+v", r.Calls[2])
	}
	if _, err := sse(t, `{"choices":[{"delta":{"content":"hi"}}]}`, `[DONE]`).Complete(ctx, Request{}); !errors.Is(err, errCut) {
		t.Errorf("[DONE] without finish_reason: %v", err)
	}
	rawErrSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"error":{"message":"quota exceeded"}}`))
	}))
	t.Cleanup(rawErrSrv.Close)
	if _, err := (&Model{Slug: "test/m", ID: "m", BaseURL: rawErrSrv.URL}).Complete(ctx, Request{}); err == nil || !strings.Contains(err.Error(), "quota exceeded") {
		t.Errorf("http 200 raw json error: %v", err)
	}
}

func TestRepairJSONPreservesStringsAndTrailingSlash(t *testing.T) {
	in := `{"content":"a = []byte{1,}, b = [2,]",`
	out, ok := RepairJSON(in)
	if !ok || !strings.Contains(string(out), `{1,}`) || !strings.Contains(string(out), `[2,]`) {
		t.Fatalf("RepairJSON corrupted string literal: %v %s", ok, out)
	}
	out2, ok2 := RepairJSON(`{"a":"foo\`)
	if !ok2 || !json.Valid(out2) {
		t.Fatalf("dangling backslash: %v %s", ok2, out2)
	}
}

func TestAccumulatorEdgeCases(t *testing.T) {
	var a Accumulator
	a.Add(Delta{Call: &CallDelta{Index: 0, ID: "c1", Name: "read", Args: ""}})
	a.Add(Delta{Call: &CallDelta{Index: 0, Name: "read"}})
	a.Add(Delta{Usage: &Usage{In: 50, Out: 10}})
	a.Add(Delta{Usage: &Usage{}})
	a.Add(Delta{Finish: "length"})
	r := a.Reply()
	if len(r.Calls) != 1 || r.Calls[0].Name != "read" || r.Calls[0].IsError {
		t.Fatalf("calls %+v", r.Calls)
	}
	if r.Usage.In != 50 || r.Usage.Out != 10 {
		t.Fatalf("empty usage overwrote real usage: %+v", r.Usage)
	}
}

func TestCostCacheFallbackAndLoadFacts(t *testing.T) {
	f := Facts{PriceIn: 2, PriceOut: 4}
	if c := f.Cost(Usage{In: 1_000_000, CacheRead: 500_000}, time.Now()); c != 2 {
		t.Fatalf("cache read cost without PriceCacheRead = %v, want 2", c)
	}
	dir := t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", 500)
	}))
	t.Cleanup(srv.Close)
	cache := dir + "/models-p.json"
	if err := writeJSONForTest(cache, `{"data":[{"id":"m1","limit":{"context":100000}}]}`); err != nil {
		t.Fatal(err)
	}
	got, err := loadFacts(context.Background(), "p", srv.URL, map[string]string{"Authorization": "Bearer k"}, dir)
	if err != nil || got["m1"].Context != 100000 {
		t.Fatalf("stale fallback on 500 failed: %+v %v", got, err)
	}
}

func writeJSONForTest(path, body string) error {
	return writeCacheFile(path, []byte(body))
}

func writeCacheFile(path string, b []byte) error {
	f, err := osCreate(path)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	_ = f.Close()
	return err
}

var osCreate = func(path string) (interface {
	Write([]byte) (int, error)
	Close() error
}, error) {
	return os.Create(path)
}

func TestOddChunksKeepWhatDecodes(t *testing.T) {
	r, err := sse(t, `{"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"cost":"0.1"}}`).Complete(context.Background(), Request{})
	if err != nil || r.Text != "ok" || r.Finish != "stop" {
		t.Errorf("reply %+v %v", r, err)
	}
}

func TestLostCall(t *testing.T) {
	for want, chunk := range map[string]string{
		"lost":     `{"choices":[{"delta":{"content":"now"},"finish_reason":"tool_calls"}]}`,
		"nameless": `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"arguments":"{}"}}]},"finish_reason":"stop"}]}`,
	} {
		if r, err := sse(t, chunk).Complete(context.Background(), Request{}); err != nil || !r.LostCall || len(r.Calls) != 0 {
			t.Errorf("%s: %+v %v", want, r, err)
		}
	}
	if r, err := sse(t, `{"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`).Complete(context.Background(), Request{}); err != nil || r.LostCall {
		t.Errorf("plain reply: %+v %v", r, err)
	}
}

func TestInterrupted(t *testing.T) {
	if !Interrupted(fmt.Errorf("m: %w", errCut)) || !Interrupted(errStalled) || !Interrupted(readError(io.ErrUnexpectedEOF)) {
		t.Error("a dropped stream must count as interrupted")
	}
	if Interrupted(nil) || Interrupted(readError(bufio.ErrTooLong)) || Interrupted(&statusError{Code: 400}) {
		t.Error("only a dropped stream may count as interrupted")
	}
}

func TestEmptyReplyIsNotSentBack(t *testing.T) {
	m := &Model{Provider: "go", ID: "x"}
	w := m.wireMessages(Request{Messages: []Message{UserText("q"), {Role: Assistant}, UserText("go on")}})
	for _, msg := range w {
		if msg.Role == "assistant" {
			t.Errorf("sent an empty reply back: %+v", msg)
		}
	}
}
