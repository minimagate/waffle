package model

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

type Model struct {
	Tier     string
	Slug     string
	Provider string
	ID       string
	BaseURL  string
	Key      string
	Facts    Facts
	Effort   string
	Wire     Wire
}

type Wire struct {
	API            string
	Headers        map[string]string
	SessionHeader  string
	CacheKey       string
	MaxTokensField string
}

func (m *Model) LowEffort() string {
	for _, l := range []string{"none", "minimal", "low"} {
		if slices.Contains(m.Facts.Efforts, l) {
			return l
		}
	}
	return ""
}

type wireCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type wireMsg struct {
	Role             string     `json:"role"`
	Content          any        `json:"content"`
	ReasoningContent string     `json:"reasoning_content,omitempty"`
	Reasoning        string     `json:"reasoning,omitempty"`
	ToolCalls        []wireCall `json:"tool_calls,omitempty"`
	ToolCallID       string     `json:"tool_call_id,omitempty"`
}

type wirePart struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	ImageURL *struct {
		URL string `json:"url"`
	} `json:"image_url,omitempty"`
}

func (m *Model) wireMessages(req Request) []wireMsg {
	var out []wireMsg
	if req.System != "" {
		out = append(out, wireMsg{Role: "system", Content: req.System})
	}
	for _, msg := range req.Messages {
		switch msg.Role {
		case User:
			var parts []wirePart
			hasImage := false
			for _, b := range msg.Blocks {
				switch b.Type {
				case ToolResult:
					out = append(out, wireMsg{Role: "tool", ToolCallID: b.CallID, Content: b.Text})
				case Text:
					parts = append(parts, wirePart{Type: "text", Text: b.Text})
				case Image:
					if m.Facts.Vision {
						hasImage = true
						p := wirePart{Type: "image_url", ImageURL: &struct {
							URL string `json:"url"`
						}{URL: "data:" + b.MediaType + ";base64," + b.Data}}
						parts = append(parts, p)
					} else {
						parts = append(parts, wirePart{Type: "text", Text: "[image " + b.Path + " not sent: this model has no image input]"})
					}
				}
			}
			if len(parts) == 0 {
				continue
			}
			if hasImage {
				out = append(out, wireMsg{Role: "user", Content: parts})
			} else {
				var sb strings.Builder
				for i, p := range parts {
					if i > 0 {
						sb.WriteString("\n\n")
					}
					sb.WriteString(p.Text)
				}
				out = append(out, wireMsg{Role: "user", Content: sb.String()})
			}
		case Assistant:
			w := wireMsg{Role: "assistant"}
			var text strings.Builder
			for _, b := range msg.Blocks {
				switch b.Type {
				case Text:
					text.WriteString(b.Text)
				case Reasoning:
					if b.Provider == m.ProviderTag() {
						if m.Facts.ReasoningField == "reasoning" {
							w.Reasoning += b.Text
						} else {
							w.ReasoningContent += b.Text
						}
					}
				case ToolCall:
					c := wireCall{ID: b.CallID, Type: "function"}
					c.Function.Name = b.Name
					c.Function.Arguments = string(b.Args)
					if c.Function.Arguments == "" {
						c.Function.Arguments = "{}"
					}
					w.ToolCalls = append(w.ToolCalls, c)
				}
			}
			if text.Len() == 0 && w.Reasoning == "" && w.ReasoningContent == "" && len(w.ToolCalls) == 0 {
				continue
			}
			w.Content = text.String()
			out = append(out, w)
		}
	}
	return out
}

func (m *Model) body(req Request) ([]byte, error) {
	type tool struct {
		Type     string     `json:"type"`
		Function ToolSchema `json:"function"`
	}
	body := map[string]any{
		"model":          m.ID,
		"messages":       m.wireMessages(req),
		"stream":         true,
		"stream_options": map[string]any{"include_usage": true},
	}
	if len(req.Tools) > 0 {
		var ts []tool
		for _, t := range req.Tools {
			ts = append(ts, tool{Type: "function", Function: t})
		}
		body["tools"] = ts
	}
	effort := req.Effort
	if effort == "" {
		effort = m.Effort
	}
	if effort != "" && len(m.Facts.Efforts) > 0 {
		body["reasoning_effort"] = effort
	}
	if req.MaxTokens > 0 {
		field := m.Wire.MaxTokensField
		if field == "" {
			field = "max_tokens"
		}
		body[field] = req.MaxTokens
	}
	if m.Wire.CacheKey != "" && req.Session != "" {
		body[m.Wire.CacheKey] = req.Session
	}
	if req.Temperature != nil {
		body["temperature"] = *req.Temperature
	}
	return json.Marshal(body)
}

type statusError struct {
	Code int
	Body string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("%d: %s", e.Code, e.Body)
}

func retryable(err error) bool {
	var se *statusError
	if errors.As(err, &se) {
		return se.Code == 429 || se.Code >= 500
	}
	return !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}

var retryDelay = 700 * time.Millisecond

type headerSetter interface{ Set(key, value string) }

func (m *Model) open(ctx context.Context, req Request) (*http.Response, error) {
	payload, err := m.body(req)
	if err != nil {
		return nil, err
	}
	return m.post(ctx, "/chat/completions", payload, func(h headerSetter) {
		if m.Key != "" {
			h.Set("Authorization", "Bearer "+m.Key)
		}
	}, req)
}

func (m *Model) post(ctx context.Context, path string, payload []byte, auth func(headerSetter), req Request) (*http.Response, error) {
	var last error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt*attempt) * retryDelay):
			}
		}
		hr, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(m.BaseURL, "/")+path, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		hr.Header.Set("Content-Type", "application/json")
		hr.Header.Set("Accept", "text/event-stream")
		hr.Header.Set("User-Agent", UserAgent())
		auth(hr.Header)
		if req.Session != "" && m.Wire.SessionHeader != "" {
			hr.Header.Set(m.Wire.SessionHeader, req.Session)
		}
		for k, v := range m.Wire.Headers {
			hr.Header.Set(k, v)
		}
		resp, err := httpClient.Do(hr)
		if err != nil {
			last = err
			if !retryable(err) {
				return nil, err
			}
			continue
		}
		if resp.StatusCode != 200 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			last = &statusError{Code: resp.StatusCode, Body: strings.TrimSpace(string(b))}
			if !retryable(last) {
				return nil, last
			}
			continue
		}
		return resp, nil
	}
	return nil, last
}

type chunk struct {
	Choices []struct {
		Delta struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
			Reasoning        string `json:"reasoning"`
			ToolCalls        []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens        int `json:"prompt_tokens"`
		CompletionTokens    int `json:"completion_tokens"`
		PromptTokensDetails struct {
			CachedTokens int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
		PromptCacheHitTokens int      `json:"prompt_cache_hit_tokens"`
		Cost                 *float64 `json:"cost"`
		Opencode             *struct {
			ListCost *float64 `json:"list_cost"`
		} `json:"opencode"`
	} `json:"usage"`
	Error json.RawMessage `json:"error"`
}

func providerError(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var obj struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &obj) == nil && obj.Message != "" {
		return obj.Message
	}
	return string(raw)
}

const stallTimeout = 2 * time.Minute

type interrupted struct{ error }

func (i interrupted) Unwrap() error { return i.error }

func Interrupted(err error) bool {
	var i interrupted
	return errors.As(err, &i)
}

func readError(err error) error {
	if errors.Is(err, bufio.ErrTooLong) {
		return err
	}
	return interrupted{err}
}

func decodeEvent(data []byte, v any) bool {
	err := json.Unmarshal(data, v)
	var wrongType *json.UnmarshalTypeError
	return err == nil || errors.As(err, &wrongType)
}

var errStalled error = interrupted{errors.New("the model stopped sending data for 2 minutes")}

var errCut error = interrupted{errors.New("the model's reply stopped before it finished")}

var httpClient = &http.Client{Transport: func() http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = stallTimeout
	return t
}()}

func (m *Model) Stream(ctx context.Context, req Request) (<-chan Delta, error) {
	if m.Wire.API == "anthropic" {
		return m.streamAnthropic(ctx, req)
	}
	reqCtx, reqCancel := context.WithCancel(ctx)
	resp, err := m.open(reqCtx, req)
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
		finished := false
		seenData := false
		var rawBody strings.Builder
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 0, 1<<16), 1<<24)
		for sc.Scan() {
			idle.Reset(stallTimeout)
			line := sc.Text()
			if !strings.HasPrefix(line, "data:") {
				if !seenData && line != "" && !strings.HasPrefix(line, ":") && !strings.HasPrefix(line, "event:") && !strings.HasPrefix(line, "id:") && !strings.HasPrefix(line, "retry:") {
					if rawBody.Len() < 64<<10 {
						rawBody.WriteString(line)
						rawBody.WriteByte('\n')
					}
					var c chunk
					if json.Unmarshal([]byte(line), &c) == nil {
						if msg := providerError(c.Error); msg != "" {
							idle.Stop()
							send(Delta{Err: errors.New(msg)})
							return
						}
					}
				}
				continue
			}
			seenData = true
			data := strings.TrimSpace(line[5:])
			if data == "[DONE]" {
				break
			}
			var c chunk
			if !decodeEvent([]byte(data), &c) {
				continue
			}
			if msg := providerError(c.Error); msg != "" {
				idle.Stop()
				send(Delta{Err: errors.New(msg)})
				return
			}
			for _, ch := range c.Choices {
				d := ch.Delta
				if d.Content != "" && !send(Delta{Text: d.Content}) {
					idle.Stop()
					return
				}
				r := d.ReasoningContent
				if r == "" {
					r = d.Reasoning
				}
				if r != "" && !send(Delta{Reasoning: r}) {
					idle.Stop()
					return
				}
				for _, tc := range d.ToolCalls {
					if !send(Delta{Call: &CallDelta{Index: tc.Index, ID: tc.ID, Name: tc.Function.Name, Args: tc.Function.Arguments}}) {
						idle.Stop()
						return
					}
				}
				if ch.FinishReason != "" {
					finished = true
					if !send(Delta{Finish: ch.FinishReason}) {
						idle.Stop()
						return
					}
				}
			}
			if c.Usage != nil {
				u := Usage{
					In:        c.Usage.PromptTokens,
					Out:       c.Usage.CompletionTokens,
					CacheRead: c.Usage.PromptTokensDetails.CachedTokens,
				}
				if u.CacheRead == 0 {
					u.CacheRead = c.Usage.PromptCacheHitTokens
				}
				switch {
				case c.Usage.Opencode != nil && c.Usage.Opencode.ListCost != nil:
					u.Cost, u.HasCost = *c.Usage.Opencode.ListCost, true
				case c.Usage.Cost != nil:
					u.Cost, u.HasCost = *c.Usage.Cost, true
				}
				if !send(Delta{Usage: &u}) {
					idle.Stop()
					return
				}
			}
		}
		idle.Stop()
		if !seenData && rawBody.Len() > 0 {
			var c chunk
			if json.Unmarshal([]byte(rawBody.String()), &c) == nil {
				if msg := providerError(c.Error); msg != "" {
					send(Delta{Err: errors.New(msg)})
					return
				}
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

type Reply struct {
	Text      string
	Reasoning string
	Thoughts  []Block
	Calls     []Block
	Usage     Usage
	Finish    string
	LostCall  bool
}

func (r Reply) Message(provider string) Message {
	msg := Message{Role: Assistant, Finish: r.Finish}
	signed := false
	for _, t := range r.Thoughts {
		if t.Signature != "" || t.Data != "" {
			signed = true
		}
	}
	switch {
	case signed:
		for _, t := range r.Thoughts {
			t.Type, t.Provider = Reasoning, provider
			msg.Blocks = append(msg.Blocks, t)
		}
	case r.Reasoning != "":
		msg.Blocks = append(msg.Blocks, Block{Type: Reasoning, Text: r.Reasoning, Provider: provider})
	}
	if r.Text != "" {
		msg.Blocks = append(msg.Blocks, Block{Type: Text, Text: r.Text})
	}
	msg.Blocks = append(msg.Blocks, r.Calls...)
	return msg
}

type Accumulator struct {
	text, reasoning strings.Builder
	thoughts        []Block
	calls           []*CallDelta
	byIndex         map[int]*CallDelta
	usage           Usage
	finish          string
}

func (a *Accumulator) Add(d Delta) {
	a.text.WriteString(d.Text)
	a.reasoning.WriteString(d.Reasoning)
	if d.Thought {
		a.thoughts = append(a.thoughts, Block{})
	}
	if d.Reasoning != "" {
		if n := len(a.thoughts); n == 0 || a.thoughts[n-1].Signature != "" || a.thoughts[n-1].Data != "" {
			a.thoughts = append(a.thoughts, Block{})
		}
		a.thoughts[len(a.thoughts)-1].Text += d.Reasoning
	}
	if d.Signature != "" {
		if n := len(a.thoughts); n == 0 || a.thoughts[n-1].Data != "" {
			a.thoughts = append(a.thoughts, Block{})
		}
		a.thoughts[len(a.thoughts)-1].Signature += d.Signature
	}
	if d.Redacted != "" {
		a.thoughts = append(a.thoughts, Block{Data: d.Redacted})
	}
	if d.Call != nil {
		if a.byIndex == nil {
			a.byIndex = map[int]*CallDelta{}
		}
		c := a.byIndex[d.Call.Index]
		if c == nil || d.Call.ID != "" && c.ID != "" && d.Call.ID != c.ID {
			c = &CallDelta{Index: d.Call.Index}
			a.byIndex[d.Call.Index] = c
			a.calls = append(a.calls, c)
		}
		if d.Call.ID != "" {
			c.ID = d.Call.ID
		}
		if d.Call.Name != "" && c.Name == "" {
			c.Name = d.Call.Name
		}
		c.Args += d.Call.Args
	}
	if d.Usage != nil && (d.Usage.In > 0 || d.Usage.Out > 0 || d.Usage.CacheRead > 0 || d.Usage.HasCost) {
		a.usage = *d.Usage
	}
	if d.Finish != "" {
		a.finish = d.Finish
	}
}

func (a *Accumulator) Reply() Reply {
	r := Reply{Text: a.text.String(), Reasoning: a.reasoning.String(), Thoughts: a.thoughts, Usage: a.usage, Finish: a.finish}
	for i, c := range a.calls {
		if c.Name == "" {
			r.LostCall = true
			continue
		}
		id := c.ID
		if id == "" {
			id = fmt.Sprintf("call_%d_%d", time.Now().UnixNano(), i)
		}
		b := Block{Type: ToolCall, CallID: id, Name: c.Name}
		switch args, ok := RepairJSON(c.Args); {
		case a.finish == "length" && strings.TrimSpace(c.Args) != "" && !json.Valid([]byte(c.Args)):
			b.Args, b.IsError = json.RawMessage("{}"), true
			b.Text = "The reply hit the model's output limit in the middle of this call, so it did not run. Send it again in smaller pieces, for example a shorter write followed by edits."
		case !ok:
			b.Args, b.IsError = args, true
			b.Text = "The arguments were not valid JSON and could not be repaired: " + clipArgs(c.Args) + "\nSend the call again with valid JSON."
		default:
			b.Args = args
		}
		r.Calls = append(r.Calls, b)
	}
	r.LostCall = r.LostCall || len(r.Calls) == 0 && a.finish == "tool_calls"
	return r
}

func clipArgs(s string) string {
	if len(s) <= 500 {
		return s
	}
	n := 500
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

func (m *Model) Complete(ctx context.Context, req Request) (Reply, error) {
	ch, err := m.Stream(ctx, req)
	if err != nil {
		return Reply{}, err
	}
	var acc Accumulator
	for d := range ch {
		if d.Err != nil {
			return acc.Reply(), d.Err
		}
		acc.Add(d)
	}
	if ctx.Err() != nil {
		return acc.Reply(), ctx.Err()
	}
	return acc.Reply(), nil
}

func RepairJSON(s string) (json.RawMessage, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return json.RawMessage("{}"), true
	}
	if json.Valid([]byte(s)) {
		return json.RawMessage(s), true
	}
	t := strings.TrimPrefix(strings.TrimPrefix(s, "```json"), "```")
	t = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(t), "```"))
	if json.Valid([]byte(t)) {
		return json.RawMessage(t), true
	}
	var stack []byte
	inStr, esc := false, false
	for i := 0; i < len(t); i++ {
		c := t[i]
		if inStr {
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			stack = append(stack, '}')
		case '[':
			stack = append(stack, ']')
		case '}', ']':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	fixed := t
	if inStr {
		if esc {
			fixed = strings.TrimSuffix(fixed, `\`)
		}
		fixed += `"`
	}
	fixed = strings.TrimRight(fixed, ", \n\t")
	for i := len(stack) - 1; i >= 0; i-- {
		fixed += string(stack[i])
	}
	fixed = stripTrailingCommas(fixed)
	if json.Valid([]byte(fixed)) {
		return json.RawMessage(fixed), true
	}
	return json.RawMessage("{}"), false
}

func stripTrailingCommas(s string) string {
	var out strings.Builder
	out.Grow(len(s))
	inStr, esc := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			out.WriteByte(c)
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			out.WriteByte(c)
			continue
		}
		if c == ',' {
			j := i + 1
			for j < len(s) && slices.Contains([]byte{' ', '\t', '\r', '\n'}, s[j]) {
				j++
			}
			if j < len(s) && (s[j] == '}' || s[j] == ']') {
				continue
			}
		}
		out.WriteByte(c)
	}
	return out.String()
}
