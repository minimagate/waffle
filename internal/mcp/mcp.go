package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/tool"
)

const connectTimeout = 30 * time.Second

type Status struct {
	Name  string
	Tools []string
	Err   error
}

type Hub struct {
	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	mu       sync.Mutex
	servers  []*server
	tools    []tool.Tool
	status   []Status
	warnings []string
	closed   bool
}

type server struct {
	name string
	conn conn
}

func Start(servers map[string]config.MCP, dir string) *Hub {
	ctx, cancel := context.WithCancel(context.Background())
	h := &Hub{ctx: ctx, cancel: cancel, done: make(chan struct{})}
	names := make([]string, 0, len(servers))
	for n := range servers {
		names = append(names, n)
	}
	sort.Strings(names)
	results := make([]Status, len(names))
	tools := make([][]tool.Tool, len(names))
	var wg sync.WaitGroup
	for i, n := range names {
		cfg := servers[n]
		for _, p := range append(append([]string(nil), cfg.Tools...), cfg.Read...) {
			if _, err := filepath.Match(p, ""); err != nil {
				h.warnings = append(h.warnings, fmt.Sprintf("mcp %s: invalid glob pattern %q: %v", n, p, err))
			}
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sctx, scancel := context.WithTimeout(h.ctx, connectTimeout)
			defer scancel()
			srv, ts, err := connect(sctx, n, cfg, dir)
			if err != nil {
				results[i] = Status{Name: n, Err: err}
				return
			}
			h.mu.Lock()
			if h.closed {
				h.mu.Unlock()
				srv.conn.close()
				return
			}
			h.servers = append(h.servers, srv)
			h.mu.Unlock()
			st := Status{Name: n}
			for _, t := range ts {
				st.Tools = append(st.Tools, t.Name())
			}
			results[i] = st
			tools[i] = ts
		}()
	}
	go func() {
		wg.Wait()
		h.mu.Lock()
		h.status = results
		if !h.closed {
			h.tools = nil
			for _, ts := range tools {
				h.tools = append(h.tools, ts...)
			}
		}
		h.mu.Unlock()
		close(h.done)
	}()
	return h
}

func (h *Hub) Wait(ctx context.Context) ([]tool.Tool, error) {
	select {
	case <-h.done:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.tools, nil
}

func (h *Hub) Ready() bool {
	select {
	case <-h.done:
		return true
	default:
		return false
	}
}

func (h *Hub) Status() []Status {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Status(nil), h.status...)
}

func (h *Hub) Warnings() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.warnings...)
}

func (h *Hub) Close() {
	h.cancel()
	h.mu.Lock()
	servers := h.servers
	h.servers = nil
	h.tools = nil
	h.closed = true
	h.mu.Unlock()
	var wg sync.WaitGroup
	for _, s := range servers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.conn.close()
		}()
	}
	wg.Wait()
}

func handshake(ctx context.Context, c conn) error {
	init := map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "waffle", "version": model.Version},
	}
	if err := c.call(ctx, "initialize", init, nil); err != nil {
		return fmt.Errorf("initialize: %w", err)
	}
	return c.notify("notifications/initialized", nil)
}

func connect(ctx context.Context, name string, cfg config.MCP, dir string) (*server, []tool.Tool, error) {
	var c conn
	switch {
	case cfg.URL != "":
		headers := map[string]string{}
		for k, v := range cfg.Headers {
			headers[k] = v
		}
		if cfg.KeyEnv != "" || cfg.KeyCmd != "" {
			key, err := config.Key(cfg.KeyEnv, cfg.KeyCmd)
			if err != nil {
				return nil, nil, err
			}
			headers["Authorization"] = "Bearer " + key
		}
		c = dialHTTP(cfg.URL, headers)
	case len(cfg.Command) > 0:
		s, err := dialStdio(cfg.Command, cfg.Env, dir)
		if err != nil {
			return nil, nil, err
		}
		c = s
	default:
		return nil, nil, fmt.Errorf("set command or url")
	}
	if err := handshake(ctx, c); err != nil {
		c.close()
		return nil, nil, err
	}
	if h, ok := c.(*httpConn); ok {
		h.reinit = func(ctx context.Context) error { return handshake(ctx, h) }
	}
	srv := &server{name: name, conn: c}
	var list []remote
	cursor := ""
	seen := map[string]bool{}
	for pages := 0; pages < 100; pages++ {
		var page struct {
			Tools      []remote `json:"tools"`
			NextCursor string   `json:"nextCursor"`
		}
		var params any
		if cursor != "" {
			params = map[string]any{"cursor": cursor}
		}
		if err := c.call(ctx, "tools/list", params, &page); err != nil {
			c.close()
			return nil, nil, fmt.Errorf("tools/list: %w", err)
		}
		list = append(list, page.Tools...)
		if page.NextCursor == "" || seen[page.NextCursor] {
			break
		}
		seen[page.NextCursor] = true
		cursor = page.NextCursor
	}
	var tools []tool.Tool
	for _, r := range list {
		if len(cfg.Tools) > 0 && !matches(cfg.Tools, r.Name) {
			continue
		}
		effect := tool.Exec
		if r.Annotations.ReadOnly || matches(cfg.Read, r.Name) {
			effect = tool.Read
		}
		tools = append(tools, &remoteTool{srv: srv, name: toolName(name, r.Name), remote: r.Name, desc: r.Description, schema: schema(r.InputSchema), effect: effect})
	}
	return srv, tools, nil
}

func matches(patterns []string, name string) bool {
	for _, p := range patterns {
		if ok, _ := filepath.Match(p, name); ok {
			return true
		}
	}
	return false
}

var unsafe = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

func toolName(server, name string) string {
	n := unsafe.ReplaceAllString(server+"_"+name, "_")
	if len(n) > 64 {
		n = n[:64]
	}
	return n
}

func schema(raw json.RawMessage) json.RawMessage {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil || m == nil {
		m = map[string]any{}
	}
	m["type"] = "object"
	if _, ok := m["properties"]; !ok {
		m["properties"] = map[string]any{}
	}
	b, _ := json.Marshal(m)
	return b
}

type remote struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Annotations struct {
		ReadOnly bool `json:"readOnlyHint"`
	} `json:"annotations"`
}

type remoteTool struct {
	srv    *server
	name   string
	remote string
	desc   string
	schema json.RawMessage
	effect tool.Effect
}

func (t *remoteTool) Name() string            { return t.name }
func (t *remoteTool) Description() string     { return t.desc }
func (t *remoteTool) Schema() json.RawMessage { return t.schema }
func (t *remoteTool) Effect() tool.Effect     { return t.effect }
func (t *remoteTool) Source() string          { return t.srv.name }

func (t *remoteTool) Run(ctx context.Context, env *tool.Env, input json.RawMessage) tool.Result {
	if trimmed := strings.TrimSpace(string(input)); trimmed == "" || trimmed == "null" {
		input = json.RawMessage("{}")
	}
	var out struct {
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Data     string `json:"data"`
			MimeType string `json:"mimeType"`
			URI      string `json:"uri"`
			Name     string `json:"name"`
			Resource *struct {
				URI  string `json:"uri"`
				Text string `json:"text"`
			} `json:"resource"`
		} `json:"content"`
		Structured json.RawMessage `json:"structuredContent"`
		IsError    bool            `json:"isError"`
	}
	err := t.srv.conn.call(ctx, "tools/call", map[string]any{"name": t.remote, "arguments": input}, &out)
	if err != nil {
		return tool.Errorf("%s: %v", t.srv.name, err)
	}
	var parts []string
	res := tool.Result{IsError: out.IsError}
	for _, c := range out.Content {
		switch c.Type {
		case "text":
			parts = append(parts, c.Text)
		case "image":
			if res.Image == nil {
				res.Image = &model.Block{Type: model.Image, MediaType: c.MimeType, Data: c.Data}
			}
			parts = append(parts, "[image "+c.MimeType+"]")
		case "resource":
			if c.Resource != nil {
				parts = append(parts, fmt.Sprintf("[resource %s]\n%s", c.Resource.URI, c.Resource.Text))
			}
		case "resource_link":
			switch {
			case c.Name != "" && c.URI != "":
				parts = append(parts, fmt.Sprintf("[resource link %s: %s]", c.Name, c.URI))
			case c.URI != "":
				parts = append(parts, fmt.Sprintf("[resource link: %s]", c.URI))
			default:
				parts = append(parts, "[resource link]")
			}
		}
	}
	if len(parts) == 0 && len(out.Structured) > 0 {
		parts = append(parts, string(out.Structured))
	}
	res.Content = tool.Clip(strings.Join(parts, "\n"))
	if res.Content == "" {
		res.Content = "(no output)"
	}
	return res
}
