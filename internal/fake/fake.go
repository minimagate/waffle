package fake

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

type Call struct {
	ID   string
	Name string
	Args any
	Raw  string
}

type Reply struct {
	Text      string
	Reasoning string
	Calls     []Call
	Finish    string
	In, Out   int
	Status    int
	Error     string
	Chunk     int
	Hang      bool
	Cut       bool
	Delay     time.Duration
}

type Message struct {
	Role       string     `json:"role"`
	Content    any        `json:"content"`
	ToolCallID string     `json:"tool_call_id"`
	ToolCalls  []wireCall `json:"tool_calls"`
}

type wireCall struct {
	ID       string `json:"id"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

func (m Message) Text() string {
	switch c := m.Content.(type) {
	case string:
		return c
	case []any:
		var parts []string
		for _, p := range c {
			if mp, ok := p.(map[string]any); ok {
				if s, ok := mp["text"].(string); ok {
					parts = append(parts, s)
				}
			}
		}
		return strings.Join(parts, "\n\n")
	}
	return ""
}

type Request struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Tools    []struct {
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	} `json:"tools"`
	MaxTokens int    `json:"max_tokens"`
	Raw       Wire   `json:"-"`
	Route     string `json:"-"`
}

type Wire struct {
	Messages []json.RawMessage `json:"messages"`
	Tools    json.RawMessage   `json:"tools"`
}

func (r Request) System() string {
	if len(r.Messages) > 0 && r.Messages[0].Role == "system" {
		return r.Messages[0].Text()
	}
	return ""
}

func (r Request) Last() Message {
	if len(r.Messages) == 0 {
		return Message{}
	}
	return r.Messages[len(r.Messages)-1]
}

func (r Request) LastUser() string {
	for i := len(r.Messages) - 1; i >= 0; i-- {
		if r.Messages[i].Role == "user" {
			return r.Messages[i].Text()
		}
	}
	return ""
}

func (r Request) Results() map[string]string {
	out := map[string]string{}
	for i := len(r.Messages) - 1; i >= 0 && r.Messages[i].Role != "assistant"; i-- {
		if r.Messages[i].Role == "tool" {
			out[r.Messages[i].ToolCallID] = r.Messages[i].Text()
		}
	}
	return out
}

func (r Request) ToolNames() []string {
	var out []string
	for _, t := range r.Tools {
		out = append(out, t.Function.Name)
	}
	return out
}

type Handler func(Request) Reply

type Provider struct {
	t      testing.TB
	srv    *httptest.Server
	mu     sync.Mutex
	queues map[string][]Reply
	funcs  map[string]Handler
	reqs   []Request
	models []string
	nextID atomic.Int64
}

func New(t testing.TB, models ...string) *Provider {
	p := &Provider{t: t, queues: map[string][]Reply{}, funcs: map[string]Handler{}, models: models}
	p.srv = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.srv.Close)
	return p
}

func (p *Provider) URL() string { return p.srv.URL + "/v1" }

func (p *Provider) Script(model string, replies ...Reply) {
	p.mu.Lock()
	p.queues[model] = append(p.queues[model], replies...)
	p.mu.Unlock()
}

func (p *Provider) Handle(model string, h Handler) {
	p.mu.Lock()
	p.funcs[model] = h
	p.mu.Unlock()
}

func (p *Provider) Requests(model string) []Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []Request
	for _, r := range p.reqs {
		if model == "" || r.Model == model {
			out = append(out, r)
		}
	}
	return out
}

func (p *Provider) Pending(model string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.queues[model])
}

func (p *Provider) serve(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/models"):
		p.listModels(w)
	case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/chat/completions"):
		p.chat(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (p *Provider) listModels(w http.ResponseWriter) {
	var data []map[string]any
	for _, m := range p.models {
		data = append(data, map[string]any{
			"id":           m,
			"name":         m,
			"capabilities": map[string]any{"tools": map[string]any{"supported": true}},
			"limit":        map[string]any{"context": 200000, "output": 32000},
			"cost":         map[string]any{"text": map[string]any{"input": map[string]any{"price": 1.0}, "output": map[string]any{"price": 2.0}}},
		})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func (p *Provider) next(req Request) (Reply, bool) {
	p.mu.Lock()
	p.reqs = append(p.reqs, req)
	if q := p.queues[req.Model]; len(q) > 0 {
		rep := q[0]
		p.queues[req.Model] = q[1:]
		p.mu.Unlock()
		return rep, true
	}
	h, ok := p.funcs[req.Model]
	p.mu.Unlock()
	if ok {
		return h(req), true
	}
	return Reply{}, false
}

func (p *Provider) chat(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var req Request
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	_ = json.Unmarshal(body, &req.Raw)
	req.Route = r.Header.Get("x-opencode-session")
	rep, ok := p.next(req)
	if !ok {
		p.t.Errorf("fake: no scripted reply for model %q; last message: %.200s", req.Model, req.Last().Text())
		http.Error(w, "no script", 400)
		return
	}
	if rep.Status != 0 && rep.Status != 200 {
		http.Error(w, fmt.Sprintf(`{"error":"status %d"}`, rep.Status), rep.Status)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	send := func(v any) {
		b, _ := json.Marshal(v)
		fmt.Fprintf(w, "data: %s\n\n", b)
		if flusher != nil {
			flusher.Flush()
		}
	}
	delta := func(d map[string]any) {
		send(map[string]any{"choices": []any{map[string]any{"delta": d}}})
	}
	if rep.Delay > 0 {
		select {
		case <-time.After(rep.Delay):
		case <-r.Context().Done():
			return
		}
	}
	if rep.Reasoning != "" {
		delta(map[string]any{"reasoning_content": rep.Reasoning})
	}
	for _, piece := range split(rep.Text, rep.Chunk) {
		delta(map[string]any{"content": piece})
	}
	if rep.Error != "" {
		send(map[string]any{"error": map[string]any{"message": rep.Error}})
		return
	}
	if rep.Hang {
		<-r.Context().Done()
		return
	}
	for i, c := range rep.Calls {
		args := c.Raw
		if args == "" && c.Args != nil {
			b, _ := json.Marshal(c.Args)
			args = string(b)
		}
		id := c.ID
		if id == "" {
			id = fmt.Sprintf("call_%d_%d", p.nextID.Add(1), i)
		}
		half := len(args) / 2
		for half > 0 && half < len(args) && !utf8.RuneStart(args[half]) {
			half--
		}
		delta(map[string]any{"tool_calls": []any{map[string]any{"index": i, "id": id, "function": map[string]any{"name": c.Name, "arguments": args[:half]}}}})
		delta(map[string]any{"tool_calls": []any{map[string]any{"index": i, "function": map[string]any{"arguments": args[half:]}}}})
	}
	if rep.Cut {
		return
	}
	finish := rep.Finish
	if finish == "" {
		finish = "stop"
		if len(rep.Calls) > 0 {
			finish = "tool_calls"
		}
	}
	send(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{}, "finish_reason": finish}}})
	in, out := rep.In, rep.Out
	if in == 0 {
		in = 100
	}
	if out == 0 {
		out = 10
	}
	send(map[string]any{"choices": []any{}, "usage": map[string]any{"prompt_tokens": in, "completion_tokens": out}})
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func split(s string, n int) []string {
	if s == "" {
		return nil
	}
	if n <= 0 {
		n = 7
	}
	var out []string
	r := []rune(s)
	for len(r) > 0 {
		k := min(n, len(r))
		out = append(out, string(r[:k]))
		r = r[k:]
	}
	return out
}

func Text(s string) Reply { return Reply{Text: s} }

func Tool(name string, args any) Reply { return Reply{Calls: []Call{{Name: name, Args: args}}} }

func Allow(Request) Reply { return Reply{Text: `{"decision": "allow"}`} }

func Block(reason string) Handler {
	return func(r Request) Reply {
		b, _ := json.Marshal(map[string]string{"decision": "block", "reason": reason})
		return Reply{Text: "Reasoning done.\n" + string(b)}
	}
}
