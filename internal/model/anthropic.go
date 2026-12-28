package model

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type antCache struct {
	Type string `json:"type"`
}

var ephemeral = &antCache{Type: "ephemeral"}

type antSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

type antBlock struct {
	Type         string          `json:"type"`
	Text         string          `json:"text,omitempty"`
	Thinking     *string         `json:"thinking,omitempty"`
	Signature    string          `json:"signature,omitempty"`
	Data         string          `json:"data,omitempty"`
	ID           string          `json:"id,omitempty"`
	Name         string          `json:"name,omitempty"`
	Input        json.RawMessage `json:"input,omitempty"`
	ToolUseID    string          `json:"tool_use_id,omitempty"`
	Content      any             `json:"content,omitempty"`
	IsError      bool            `json:"is_error,omitempty"`
	Source       *antSource      `json:"source,omitempty"`
	CacheControl *antCache       `json:"cache_control,omitempty"`
}

type antMsg struct {
	Role    string     `json:"role"`
	Content []antBlock `json:"content"`
}

type antTool struct {
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	InputSchema  json.RawMessage `json:"input_schema"`
	CacheControl *antCache       `json:"cache_control,omitempty"`
}

var thinkingBudget = map[string]int{"minimal": 1024, "low": 4096, "medium": 10000, "high": 24000, "xhigh": 32000, "max": 48000}

func (m *Model) antMessages(req Request) []antMsg {
	var out []antMsg
	add := func(role string, blocks []antBlock) {
		if len(blocks) == 0 {
			return
		}
		if n := len(out); n > 0 && out[n-1].Role == role {
			if role == "user" {
				out[n-1].Content = orderUser(append(out[n-1].Content, blocks...))
			} else {
				out[n-1].Content = append(out[n-1].Content, blocks...)
			}
			return
		}
		out = append(out, antMsg{Role: role, Content: blocks})
	}
	for _, msg := range req.Messages {
		var blocks []antBlock
		switch msg.Role {
		case User:
			for _, b := range msg.Blocks {
				switch b.Type {
				case ToolResult:
					text := b.Text
					if text == "" {
						text = "(no output)"
					}
					blocks = append(blocks, antBlock{Type: "tool_result", ToolUseID: b.CallID, Content: text, IsError: b.IsError})
				case Text:
					if b.Text != "" {
						blocks = append(blocks, antBlock{Type: "text", Text: b.Text})
					}
				case Image:
					if m.Facts.Vision {
						blocks = append(blocks, antBlock{Type: "image", Source: &antSource{Type: "base64", MediaType: b.MediaType, Data: b.Data}})
					} else {
						blocks = append(blocks, antBlock{Type: "text", Text: "[image " + b.Path + " not sent: this model has no image input]"})
					}
				}
			}
			add("user", orderUser(blocks))
		case Assistant:
			for _, b := range msg.Blocks {
				switch b.Type {
				case Reasoning:
					if b.Provider != m.ProviderTag() || dropped(m.Slug, b) {
						continue
					}
					switch {
					case b.Text == "" && b.Data != "":
						blocks = append(blocks, antBlock{Type: "redacted_thinking", Data: b.Data})
					case b.Signature != "":
						blocks = append(blocks, antBlock{Type: "thinking", Thinking: &b.Text, Signature: b.Signature})
					}
				case Text:
					if strings.TrimSpace(b.Text) != "" {
						blocks = append(blocks, antBlock{Type: "text", Text: b.Text})
					}
				case ToolCall:
					args := b.Args
					if len(args) == 0 || !json.Valid(args) || strings.TrimSpace(string(args))[0] != '{' {
						args = json.RawMessage("{}")
					}
					blocks = append(blocks, antBlock{Type: "tool_use", ID: b.CallID, Name: b.Name, Input: args})
				}
			}
			add("assistant", blocks)
		}
	}
	if len(out) > 0 && out[0].Role != "user" {
		out = append([]antMsg{{Role: "user", Content: []antBlock{{Type: "text", Text: "(continue)"}}}}, out...)
	}
	return out
}

func orderUser(blocks []antBlock) []antBlock {
	var results, rest []antBlock
	for _, b := range blocks {
		if b.Type == "tool_result" {
			results = append(results, b)
		} else {
			rest = append(rest, b)
		}
	}
	return append(results, rest...)
}

var antLevels = []string{"low", "medium", "high", "xhigh", "max"}

func antEffort(effort string, supported []string) string {
	if effort == "" {
		return ""
	}
	if effort == "minimal" {
		effort = "low"
	}
	i := slices.Index(antLevels, effort)
	if i < 0 {
		return ""
	}
	if len(supported) == 0 {
		return effort
	}
	for ; i >= 0; i-- {
		if slices.Contains(supported, antLevels[i]) {
			return antLevels[i]
		}
	}
	return ""
}

func markCache(msgs []antMsg) {
	mark := func(i int) {
		if i < 0 || i >= len(msgs) || len(msgs[i].Content) == 0 {
			return
		}
		c := msgs[i].Content
		for j := len(c) - 1; j >= 0; j-- {
			if c[j].Type != "thinking" && c[j].Type != "redacted_thinking" {
				c[j].CacheControl = ephemeral
				return
			}
		}
	}
	last := len(msgs) - 1
	mark(last)
	for i := last - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			mark(i)
			return
		}
	}
}

func (m *Model) antBody(req Request) ([]byte, error) {
	msgs := m.antMessages(req)
	if !req.OneShot {
		markCache(msgs)
	}
	body := map[string]any{
		"model":    m.ID,
		"messages": msgs,
		"stream":   true,
	}
	if req.System != "" {
		body["system"] = []antBlock{{Type: "text", Text: req.System, CacheControl: ephemeral}}
	}
	if len(req.Tools) > 0 {
		var ts []antTool
		for _, t := range req.Tools {
			params := t.Parameters
			if len(params) == 0 {
				params = json.RawMessage(`{"type":"object","properties":{}}`)
			}
			ts = append(ts, antTool{Name: t.Name, Description: t.Description, InputSchema: params})
		}
		if req.System == "" {
			ts[len(ts)-1].CacheControl = ephemeral
		}
		body["tools"] = ts
	}
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 32000
		if m.Facts.Output > 0 {
			maxTokens = min(maxTokens, m.Facts.Output)
		}
	}
	effort := req.Effort
	if effort == "" {
		effort = m.Effort
	}
	_, off := noThinking.Load(m.Slug)
	adaptive := slices.Contains(m.Facts.Thinking, "adaptive") || len(m.Facts.Thinking) == 0 && !off
	switch {
	case adaptive:
		body["thinking"] = map[string]any{"type": "adaptive", "display": "summarized"}
		if e := antEffort(effort, m.Facts.Efforts); e != "" {
			body["output_config"] = map[string]any{"effort": e}
		}
	case effort != "" && slices.Contains(m.Facts.Thinking, "enabled"):
		budget, ok := thinkingBudget[effort]
		if !ok {
			budget = thinkingBudget["medium"]
		}
		if maxTokens <= budget {
			maxTokens = budget + 8000
			if m.Facts.Output > 0 && maxTokens > m.Facts.Output {
				maxTokens = m.Facts.Output
				budget = max(1024, maxTokens-4000)
			}
		}
		body["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
	}
	body["max_tokens"] = maxTokens
	return json.Marshal(body)
}

type antEvent struct {
	Type    string `json:"type"`
	Index   int    `json:"index"`
	Message struct {
		Usage antUsage `json:"usage"`
	} `json:"message"`
	ContentBlock struct {
		Type string `json:"type"`
		ID   string `json:"id"`
		Name string `json:"name"`
		Text string `json:"text"`
		Data string `json:"data"`
	} `json:"content_block"`
	Delta struct {
		Type        string `json:"type"`
		Text        string `json:"text"`
		Thinking    string `json:"thinking"`
		Signature   string `json:"signature"`
		PartialJSON string `json:"partial_json"`
		StopReason  string `json:"stop_reason"`
	} `json:"delta"`
	Usage *antUsage `json:"usage"`
	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

type antUsage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
}

var antStop = map[string]string{"end_turn": "stop", "stop_sequence": "stop", "tool_use": "tool_calls", "max_tokens": "length", "model_context_window_exceeded": "length", "pause_turn": "stop", "refusal": "content_filter"}

var (
	droppedThoughts sync.Map
	noThinking      sync.Map
)

func thoughtKey(slug string, b Block) string {
	id := b.Signature
	if id == "" {
		id = b.Data
	}
	if id == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(id))
	return slug + "\x00" + hex.EncodeToString(sum[:12])
}

func dropped(slug string, b Block) bool {
	k := thoughtKey(slug, b)
	if k == "" {
		return false
	}
	_, ok := droppedThoughts.Load(k)
	return ok
}

func (m *Model) dropThoughts(msgs []Message, keepLast bool) bool {
	last := -1
	if keepLast {
		for i := len(msgs) - 1; i >= 0; i-- {
			if msgs[i].Role == Assistant {
				last = i
				break
			}
		}
	}
	found := false
	for i, msg := range msgs {
		if msg.Role != Assistant || i == last {
			continue
		}
		for _, b := range msg.Blocks {
			if b.Type != Reasoning || b.Provider != m.ProviderTag() || dropped(m.Slug, b) {
				continue
			}
			if k := thoughtKey(m.Slug, b); k != "" {
				droppedThoughts.Store(k, true)
				found = true
			}
		}
	}
	return found
}

func badRequest(err error, text string) bool {
	var se *statusError
	return errors.As(err, &se) && se.Code == 400 && strings.Contains(se.Body, text)
}

func (m *Model) streamAnthropic(ctx context.Context, req Request) (<-chan Delta, error) {
	reqCtx, reqCancel := context.WithCancel(ctx)
	send := func() (*http.Response, error) {
		payload, err := m.antBody(req)
		if err != nil {
			return nil, err
		}
		return m.post(reqCtx, "/messages", payload, func(h headerSetter) {
			if m.Key != "" {
				h.Set("x-api-key", m.Key)
			}
			h.Set("anthropic-version", "2023-06-01")
		}, req)
	}
	resp, err := send()
	if badRequest(err, "different conversation") && m.dropThoughts(req.Messages, true) {
		resp, err = send()
	}
	if badRequest(err, "different conversation") && m.dropThoughts(req.Messages, false) {
		resp, err = send()
	}
	if err != nil && len(m.Facts.Thinking) == 0 && !badRequest(err, "different conversation") && (badRequest(err, "thinking") || badRequest(err, "effort")) {
		if _, done := noThinking.LoadOrStore(m.Slug, true); !done {
			resp, err = send()
		}
	}
	if err != nil {
		reqCancel()
		return nil, err
	}
	out := make(chan Delta, 64)
	go func() {
		defer close(out)
		defer reqCancel()
		defer resp.Body.Close()
		send := func(d Delta) bool {
			select {
			case out <- d:
				return true
			case <-ctx.Done():
				return false
			}
		}
		var stalled atomic.Bool
		idle := time.AfterFunc(stallTimeout, func() {
			stalled.Store(true)
			reqCancel()
		})
		defer idle.Stop()
		var usage Usage
		finished := false
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 0, 1<<16), 1<<24)
		for sc.Scan() {
			idle.Reset(stallTimeout)
			line := sc.Text()
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			var ev antEvent
			if !decodeEvent([]byte(strings.TrimSpace(line[5:])), &ev) {
				continue
			}
			var d Delta
			switch ev.Type {
			case "error":
				err := errors.New("the provider returned an error")
				if ev.Error != nil {
					err = errors.New(ev.Error.Type + ": " + ev.Error.Message)
					if ev.Error.Type == "overloaded_error" || ev.Error.Type == "api_error" {
						err = interrupted{err}
					}
				}
				send(Delta{Err: err})
				return
			case "message_start":
				u := ev.Message.Usage
				usage.In = u.InputTokens + u.CacheReadInputTokens + u.CacheCreationInputTokens
				usage.CacheRead = u.CacheReadInputTokens
				usage.CacheWrite = u.CacheCreationInputTokens
				usage.Out = u.OutputTokens
				u2 := usage
				d.Usage = &u2
			case "content_block_start":
				switch ev.ContentBlock.Type {
				case "thinking":
					d.Thought = true
				case "tool_use":
					d.Call = &CallDelta{Index: ev.Index, ID: ev.ContentBlock.ID, Name: ev.ContentBlock.Name}
				case "text":
					d.Text = ev.ContentBlock.Text
				case "redacted_thinking":
					d.Redacted = ev.ContentBlock.Data
				default:
					continue
				}
			case "content_block_delta":
				switch ev.Delta.Type {
				case "text_delta":
					d.Text = ev.Delta.Text
				case "thinking_delta":
					d.Reasoning = ev.Delta.Thinking
				case "signature_delta":
					d.Signature = ev.Delta.Signature
				case "input_json_delta":
					d.Call = &CallDelta{Index: ev.Index, Args: ev.Delta.PartialJSON}
				default:
					continue
				}
			case "message_delta":
				if ev.Usage != nil {
					usage.Out = ev.Usage.OutputTokens
					if ev.Usage.InputTokens > 0 || ev.Usage.CacheReadInputTokens > 0 {
						usage.In = ev.Usage.InputTokens + ev.Usage.CacheReadInputTokens + ev.Usage.CacheCreationInputTokens
						usage.CacheRead = ev.Usage.CacheReadInputTokens
						usage.CacheWrite = ev.Usage.CacheCreationInputTokens
					}
				}
				u := usage
				if !send(Delta{Usage: &u}) {
					return
				}
				if r := ev.Delta.StopReason; r != "" {
					f := antStop[r]
					if f == "" {
						f = r
					}
					d.Finish = f
					finished = true
				} else {
					continue
				}
			case "message_stop":
				finished = true
				continue
			default:
				continue
			}
			if !send(d) {
				return
			}
		}
		switch err := sc.Err(); {
		case ctx.Err() != nil:
		case finished:
		case stalled.Load():
			send(Delta{Err: errStalled})
		case err != nil:
			send(Delta{Err: readError(err)})
		default:
			send(Delta{Err: errCut})
		}
	}()
	return out, nil
}
