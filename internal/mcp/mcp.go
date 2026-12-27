package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/minimagate/waffle/internal/auth"
	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/tool"
)

const connectTimeout = 30 * time.Second

type Status struct {
	Name       string
	Tools      []string
	Err        error
	NeedsLogin bool
	Remote     bool
	Off        string
}

type Hub struct {
	cfgs     map[string]config.MCP
	dir      string
	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	mu       sync.Mutex
	servers  []*server
	tools    []tool.Tool
	status   []Status
	warnings []string
	closed   bool
	enabled  func(name string, cfg config.MCP) bool
}

type server struct {
	name string
	conn conn
}

func Start(all map[string]config.MCP, dir string, enabled func(name string, cfg config.MCP) bool) *Hub {
	ctx, cancel := context.WithCancel(context.Background())
	h := &Hub{cfgs: all, dir: dir, ctx: ctx, cancel: cancel, done: make(chan struct{}), enabled: enabled}
	servers := map[string]config.MCP{}
	var off []Status
	for n, c := range all {
		switch {
		case c.Disabled:
			off = append(off, Status{Name: n, Remote: c.URL != "", Off: "disabled in settings"})
		case c.Origin == "repo" && (enabled == nil || !enabled(n, c)):
			off = append(off, Status{Name: n, Remote: c.URL != "", Off: "from this repository's .mcp.json: /mcp enable " + n + " to start it"})
		default:
			servers[n] = c
		}
	}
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
				results[i] = Status{Name: n, Err: err, NeedsLogin: errors.Is(err, ErrNeedsLogin), Remote: cfg.URL != ""}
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
			st := Status{Name: n, Remote: cfg.URL != ""}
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
		h.status = append(results, off...)
		sort.Slice(h.status, func(i, j int) bool { return h.status[i].Name < h.status[j].Name })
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

func (h *Hub) Config(name string) (config.MCP, bool) {
	c, ok := h.cfgs[name]
	return c, ok
}

func (h *Hub) Allowed(name string) error {
	cfg, ok := h.cfgs[name]
	switch {
	case !ok:
		return fmt.Errorf("no MCP server named %q", name)
	case cfg.Disabled:
		return fmt.Errorf("%s is disabled in the settings", name)
	case cfg.Origin == "repo" && (h.enabled == nil || !h.enabled(name, cfg)):
		return fmt.Errorf("%s comes from this repository's .mcp.json: run /mcp enable %s first", name, name)
	}
	return nil
}

func (h *Hub) Reconnect(ctx context.Context, name string) ([]tool.Tool, error) {
	if err := h.Allowed(name); err != nil {
		return nil, err
	}
	cfg := h.cfgs[name]
	<-h.done
	sctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	srv, ts, err := connect(sctx, name, cfg, h.dir)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		if srv != nil {
			srv.conn.close()
		}
		return nil, errors.New("closed")
	}
	st := Status{Name: name, Err: err, NeedsLogin: errors.Is(err, ErrNeedsLogin), Remote: cfg.URL != ""}
	if err == nil {
		for i, s := range h.servers {
			if s.name == name {
				go s.conn.close()
				h.servers = append(h.servers[:i], h.servers[i+1:]...)
				break
			}
		}
		h.servers = append(h.servers, srv)
		var keep []tool.Tool
		for _, t := range h.tools {
			if t.(*remoteTool).srv.name != name {
				keep = append(keep, t)
			}
		}
		h.tools = append(keep, ts...)
		for _, t := range ts {
			st.Tools = append(st.Tools, t.Name())
		}
	}
	found := false
	for i := range h.status {
		if h.status[i].Name == name {
			h.status[i], found = st, true
		}
	}
	if !found {
		h.status = append(h.status, st)
	}
	return ts, err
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
			if x, ok := config.ExpandVars(v); ok {
				headers[k] = x
			}
		}
		u, _ := config.ExpandVars(cfg.URL)
		hc := dialHTTP(u, headers)
		if cfg.KeyEnv != "" || cfg.KeyCmd != "" {
			key, err := config.Key("", cfg.KeyEnv, cfg.KeyCmd)
			if err != nil {
				return nil, nil, err
			}
			headers["Authorization"] = "Bearer " + key
		} else if !hasAuth(headers) && auth.SecureURL(u) == nil {
			hc.bearer = oauthBearer(name, u)
		}
		c = hc
	case len(cfg.Command) > 0:
		command := make([]string, len(cfg.Command))
		for i, a := range cfg.Command {
			command[i], _ = config.ExpandVars(a)
		}
		s, err := dialStdio(command, cfg.Env, dir)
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

func hasAuth(h map[string]string) bool {
	for k := range h {
		if strings.EqualFold(k, "Authorization") {
			return true
		}
	}
	return false
}

func oauthBearer(name, server string) func(context.Context, bool) (string, error) {
	return func(ctx context.Context, refresh bool) (string, error) {
		t, ok := auth.Stored(name, server)
		if !ok {
			return "", nil
		}
		if refresh || t.Expired() {
			nt, err := auth.Refresh(ctx, name, t)
			if err != nil {
				if refresh || nt.AccessToken == "" {
					return "", err
				}
				return t.AccessToken, nil
			}
			t = nt
		}
		return t.AccessToken, nil
	}
}
