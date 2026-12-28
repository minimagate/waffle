package model

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func antModel(url string) *Model {
	return &Model{Slug: "anthropic/claude-x", Provider: "anthropic", ID: "claude-x", BaseURL: url, Key: "k", Facts: Facts{Vision: true, Efforts: []string{"low", "medium", "high"}, Output: 64000}, Wire: Wire{API: "anthropic"}}
}

func TestAnthropicBodyCachesTheGrowingPrefix(t *testing.T) {
	m := antModel("")
	req := Request{
		System: "sys",
		Tools:  []ToolSchema{{Name: "read", Description: "r", Parameters: json.RawMessage(`{"type":"object"}`)}},
		Messages: []Message{
			UserText("hi"),
			{Role: Assistant, Blocks: []Block{
				{Type: Reasoning, Text: "think", Signature: "sig", Provider: "anthropic/claude-x"},
				{Type: Reasoning, Text: "other model", Provider: "go/x"},
				{Type: Text, Text: "reading"},
				{Type: ToolCall, CallID: "c1", Name: "read", Args: json.RawMessage(`{"path":"a"}`)},
			}},
			{Role: User, Blocks: []Block{{Type: Text, Text: "<waffle>note</waffle>"}, {Type: ToolResult, CallID: "c1", Text: "file"}}},
		},
		Effort: "high",
	}
	b, err := m.antBody(req)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		System   []antBlock      `json:"system"`
		Messages []antMsg        `json:"messages"`
		Thinking map[string]any  `json:"thinking"`
		Output   map[string]any  `json:"output_config"`
		Max      int             `json:"max_tokens"`
		Tools    []antTool       `json:"tools"`
		Temp     *float64        `json:"temperature"`
		Raw      json.RawMessage `json:"-"`
	}
	if err := json.Unmarshal(b, &body); err != nil {
		t.Fatal(err)
	}
	if len(body.System) != 1 || body.System[0].CacheControl == nil {
		t.Fatalf("system %+v", body.System)
	}
	if len(body.Messages) != 3 || body.Messages[1].Role != "assistant" {
		t.Fatalf("messages %s", b)
	}
	asst := body.Messages[1].Content
	if asst[0].Type != "thinking" || asst[0].Signature != "sig" || len(asst) != 3 || asst[2].Type != "tool_use" || string(asst[2].Input) != `{"path":"a"}` {
		t.Fatalf("assistant %+v", asst)
	}
	last := body.Messages[2].Content
	if last[0].Type != "tool_result" || last[0].ToolUseID != "c1" || last[1].CacheControl == nil {
		t.Fatalf("tool results go first and the last block carries the breakpoint: %+v", last)
	}
	if body.Messages[0].Content[0].CacheControl == nil {
		t.Fatal("the previous user message keeps a breakpoint, so the last request's prefix is read back")
	}
	if body.Thinking["type"] != "adaptive" || body.Output["effort"] != "high" || body.Temp != nil {
		t.Fatalf("thinking %+v output %+v", body.Thinking, body.Output)
	}
	old := antModel("")
	old.Facts.Thinking = []string{"enabled"}
	ob, _ := old.antBody(req)
	var legacy struct {
		Thinking map[string]any `json:"thinking"`
		Max      int            `json:"max_tokens"`
		Output   any            `json:"output_config"`
	}
	_ = json.Unmarshal(ob, &legacy)
	if legacy.Thinking["type"] != "enabled" || legacy.Thinking["budget_tokens"].(float64) >= float64(legacy.Max) || legacy.Output != nil {
		t.Fatalf("a model with only a budget: %s", ob)
	}
	if e := antEffort("max", []string{"low", "medium", "high"}); e != "high" {
		t.Fatalf("effort clamps to the highest supported: %q", e)
	}
	if e := antEffort("minimal", nil); e != "low" {
		t.Fatalf("minimal maps to low: %q", e)
	}
	empty := m
	er := req
	er.Messages = []Message{UserText("hi"), {Role: Assistant, Blocks: []Block{{Type: Reasoning, Signature: "s", Provider: "anthropic/claude-x"}, {Type: Text, Text: "ok"}}}, UserText("go")}
	eb, _ := empty.antBody(er)
	if !strings.Contains(string(eb), `{"type":"thinking","thinking":"","signature":"s"}`) {
		t.Fatalf("an empty thinking block goes back whole: %s", eb)
	}
	again, _ := m.antBody(req)
	if string(again) != string(b) {
		t.Fatal("the same request must give the same bytes")
	}
}

func TestAnthropicStream(t *testing.T) {
	events := []string{
		`{"type":"message_start","message":{"usage":{"input_tokens":10,"cache_read_input_tokens":900,"cache_creation_input_tokens":90,"output_tokens":1}}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"thinking"}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"hm"}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"S1"}}`,
		`{"type":"content_block_start","index":1,"content_block":{"type":"thinking","thinking":""}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"signature_delta","signature":"S2"}}`,
		`{"type":"content_block_start","index":2,"content_block":{"type":"thinking","thinking":""}}`,
		`{"type":"content_block_delta","index":2,"delta":{"type":"signature_delta","signature":"S3"}}`,
		`{"type":"content_block_start","index":3,"content_block":{"type":"text","text":""}}`,
		`{"type":"content_block_delta","index":3,"delta":{"type":"text_delta","text":"Hello"}}`,
		`{"type":"content_block_start","index":4,"content_block":{"type":"tool_use","id":"tu1","name":"bash"}}`,
		`{"type":"content_block_delta","index":4,"delta":{"type":"input_json_delta","partial_json":"{\"command\":"}}`,
		`{"type":"content_block_delta","index":4,"delta":{"type":"input_json_delta","partial_json":"\"ls\"}"}}`,
		`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":42}}`,
		`{"type":"message_stop"}`,
	}
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		if r.URL.Path != "/messages" {
			http.Error(w, "path "+r.URL.Path, 404)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, e := range events {
			var probe struct{ Type string }
			_ = json.Unmarshal([]byte(e), &probe)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", probe.Type, e)
		}
	}))
	defer srv.Close()
	r, err := antModel(srv.URL).Complete(context.Background(), Request{Messages: []Message{UserText("hi")}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Get("x-api-key") != "k" || got.Get("anthropic-version") == "" || got.Get("Authorization") != "" {
		t.Fatalf("headers %v", got)
	}
	if r.Text != "Hello" || r.Finish != "tool_calls" || len(r.Calls) != 1 || string(r.Calls[0].Args) != `{"command":"ls"}` || r.Calls[0].CallID != "tu1" {
		t.Fatalf("reply %+v", r)
	}
	if r.Usage.In != 1000 || r.Usage.CacheRead != 900 || r.Usage.CacheWrite != 90 || r.Usage.Out != 42 {
		t.Fatalf("usage %+v", r.Usage)
	}
	msg := r.Message("anthropic/claude-x")
	if msg.Blocks[0].Type != Reasoning || msg.Blocks[0].Signature != "S1" || msg.Blocks[0].Text != "hm" {
		t.Fatalf("thinking kept with its signature: %+v", msg.Blocks)
	}
	if msg.Blocks[1].Signature != "S2" || msg.Blocks[2].Signature != "S3" || msg.Blocks[1].Text != "" {
		t.Fatalf("empty thinking blocks stay apart: %+v", msg.Blocks)
	}
	f := Facts{PriceIn: 3, PriceOut: 15, PriceCacheRead: 0.3, PriceCacheWrite: 3.75}
	want := (10*3 + 900*0.3 + 90*3.75 + 42*15) / 1e6
	if c := f.Cost(r.Usage, timeZero); fmt.Sprintf("%.9f", c) != fmt.Sprintf("%.9f", want) {
		t.Fatalf("cost %v want %v", c, want)
	}
}

func TestAnthropicErrorEvent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"Overloaded\"}}\n\n")
	}))
	defer srv.Close()
	if _, err := antModel(srv.URL).Complete(context.Background(), Request{Messages: []Message{UserText("hi")}}); err == nil || !strings.Contains(err.Error(), "Overloaded") {
		t.Fatalf("error %v", err)
	}
}

var timeZero = time.Time{}

func TestAnthropicDropsThinkingBoundToAnotherPrefix(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		if strings.Contains(string(b), `"signature":"old"`) {
			http.Error(w, `{"type":"error","error":{"type":"invalid_request_error","message":"messages.1.content.0: thinking block is bound to a different conversation"}}`, 400)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"ok\"}}\n\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":1}}\n\n")
	}))
	defer srv.Close()
	m := antModel(srv.URL)
	req := Request{Session: "s1", Messages: []Message{
		UserText("hi"),
		{Role: Assistant, Blocks: []Block{{Type: Reasoning, Signature: "old", Provider: m.ProviderTag()}, {Type: Text, Text: "yes"}}},
		UserText("again"),
	}}
	r, err := m.Complete(context.Background(), req)
	if err != nil || r.Text != "ok" || len(bodies) != 2 {
		t.Fatalf("reply %+v err %v requests %d", r, err, len(bodies))
	}
	req.Messages = append(req.Messages, Message{Role: Assistant, Blocks: []Block{{Type: Reasoning, Signature: "new", Provider: m.ProviderTag()}, {Type: Text, Text: "ok"}}}, UserText("more"))
	if _, err := m.Complete(context.Background(), req); err != nil || len(bodies) != 3 {
		t.Fatalf("the next request keeps the cut: %v %d", err, len(bodies))
	}
	if strings.Contains(bodies[2], `"old"`) || !strings.Contains(bodies[2], `"new"`) {
		t.Fatalf("old thinking stays out, new thinking goes back: %s", bodies[2])
	}
}

func TestLongPromptsPayTheirTier(t *testing.T) {
	var m catalogModel
	_ = json.Unmarshal([]byte(`{"cost":{"input":0.1,"output":0.5,"cache_read":0.01,"cache_write":0.125,"tiers":[{"input":0.5,"output":2.5,"cache_read":0.05,"cache_write":0.625,"tier":{"type":"context","size":100000}}]}}`), &m)
	var f Facts
	f.fill(m)
	short := f.Cost(Usage{In: 1000, Out: 0}, timeZero)
	long := f.Cost(Usage{In: 200000, Out: 0}, timeZero)
	if fmt.Sprintf("%.6f", short) != "0.000100" || fmt.Sprintf("%.6f", long) != "0.100000" {
		t.Fatalf("short %v long %v", short, long)
	}
}

func TestAnthropicFallsBackWhenAnEndpointRefusesThinking(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), `"adaptive"`) {
			http.Error(w, `{"error":{"message":"thinking.type: adaptive is not supported"}}`, 400)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"ok\"}}\n\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":1}}\n\n")
	}))
	defer srv.Close()
	m := antModel(srv.URL)
	m.Slug = "proxy/claude-old"
	for i := 0; i < 2; i++ {
		if r, err := m.Complete(context.Background(), Request{Messages: []Message{UserText("hi")}}); err != nil || r.Text != "ok" {
			t.Fatalf("reply %+v %v", r, err)
		}
	}
	if calls != 3 {
		t.Fatalf("one refusal, then no thinking: %d calls", calls)
	}
}

func TestAnthropicEndings(t *testing.T) {
	complete := func(event string) (Reply, error) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "data: %s\n\n", event)
		}))
		defer srv.Close()
		return antModel(srv.URL).Complete(context.Background(), Request{Messages: []Message{UserText("hi")}})
	}
	for reason, want := range map[string]string{"refusal": "content_filter", "model_context_window_exceeded": "length", "end_turn": "stop"} {
		if r, err := complete(`{"type":"message_delta","delta":{"stop_reason":"` + reason + `"}}`); err != nil || r.Finish != want {
			t.Errorf("%s: finish %q %v, want %q", reason, r.Finish, err, want)
		}
	}
	for kind, want := range map[string]bool{"overloaded_error": true, "api_error": true, "invalid_request_error": false} {
		if _, err := complete(`{"type":"error","error":{"type":"` + kind + `","message":"m"}}`); err == nil || Interrupted(err) != want {
			t.Errorf("%s: %v, interrupted %v, want %v", kind, err, Interrupted(err), want)
		}
	}
}
