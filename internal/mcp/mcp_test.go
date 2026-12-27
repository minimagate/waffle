package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/tool"
)

func TestMain(m *testing.M) {
	if os.Getenv("WAFFLE_FAKE_MCP") == "1" {
		fakeServer()
		return
	}
	os.Exit(m.Run())
}

func reply(req message) map[string]any {
	switch req.Method {
	case "initialize":
		return map[string]any{"protocolVersion": protocolVersion, "capabilities": map[string]any{}, "serverInfo": map[string]any{"name": "fake"}}
	case "tools/list":
		return map[string]any{"tools": []map[string]any{
			{"name": "echo", "description": "Echo text", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}}},
			{"name": "look", "description": "Read only", "annotations": map[string]any{"readOnlyHint": true}},
		}}
	case "tools/call":
		var p struct {
			Arguments struct{ Text string } `json:"arguments"`
		}
		_ = json.Unmarshal(req.Params, &p)
		return map[string]any{"content": []map[string]any{{"type": "text", "text": "echo: " + p.Arguments.Text}}}
	}
	return nil
}

func fakeServer() {
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		var req message
		if json.Unmarshal(sc.Bytes(), &req) != nil || len(req.ID) == 0 {
			continue
		}
		if req.Method == "tools/call" {
			ping, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": "srv-1", "method": "ping"})
			fmt.Println(string(ping))
		}
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": reply(req)})
		fmt.Println(string(b))
	}
}

func check(t *testing.T, h *Hub) {
	t.Helper()
	tools, err := h.Wait(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st := h.Status(); len(st) != 1 || st[0].Err != nil {
		t.Fatalf("status %+v", st)
	}
	if len(tools) != 2 || tools[0].Name() != "fake_echo" || tools[0].Effect() != tool.Exec || tools[1].Effect() != tool.Read {
		t.Fatalf("tools %v", tools)
	}
	if !strings.Contains(string(tools[1].Schema()), `"properties":{}`) {
		t.Fatalf("schema not normalized: %s", tools[1].Schema())
	}
	res := tools[0].Run(context.Background(), nil, json.RawMessage(`{"text":"hi"}`))
	if res.IsError || res.Content != "echo: hi" {
		t.Fatalf("call %+v", res)
	}
}

func TestStdio(t *testing.T) {
	self, _ := os.Executable()
	h := Start(map[string]config.MCP{"fake": {Command: []string{self}, Env: map[string]string{"WAFFLE_FAKE_MCP": "1"}}}, t.TempDir(), nil)
	defer h.Close()
	check(t, h)
}

func TestHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req message
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.ID) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		if r.Header.Get("Authorization") != "Bearer k" {
			http.Error(w, "no key", http.StatusUnauthorized)
			return
		}
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": reply(req)})
		if req.Method == "tools/call" {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "event: message\ndata: %s\n\n", b)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Mcp-Session-Id", "s1")
		_, _ = w.Write(b)
	}))
	defer srv.Close()
	t.Setenv("FAKE_KEY", "k")
	h := Start(map[string]config.MCP{"fake": {URL: srv.URL, KeyEnv: "FAKE_KEY"}}, t.TempDir(), nil)
	defer h.Close()
	check(t, h)
}

func TestFilterAndFailure(t *testing.T) {
	self, _ := os.Executable()
	h := Start(map[string]config.MCP{
		"fake":   {Command: []string{self}, Env: map[string]string{"WAFFLE_FAKE_MCP": "1"}, Tools: []string{"echo"}, Read: []string{"ec*"}},
		"broken": {Command: []string{"/nonexistent/server"}},
	}, t.TempDir(), nil)
	defer h.Close()
	tools, _ := h.Wait(context.Background())
	if len(tools) != 1 || tools[0].Effect() != tool.Read {
		t.Fatalf("tools %v", tools)
	}
	st := h.Status()
	if st[0].Name != "broken" || st[0].Err == nil {
		t.Fatalf("status %+v", st)
	}
}

func TestHTTPSessionExpires(t *testing.T) {
	var mu sync.Mutex
	live, issued := map[string]bool{}, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req message
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		defer mu.Unlock()
		if req.Method == "initialize" {
			issued++
			sid := fmt.Sprintf("s%d", issued)
			live[sid] = true
			w.Header().Set("Mcp-Session-Id", sid)
		} else if !live[r.Header.Get("Mcp-Session-Id")] {
			http.Error(w, "unknown session", http.StatusNotFound)
			return
		}
		if len(req.ID) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": reply(req)})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	}))
	defer srv.Close()
	h := Start(map[string]config.MCP{"fake": {URL: srv.URL}}, t.TempDir(), nil)
	defer h.Close()
	check(t, h)
	mu.Lock()
	live = map[string]bool{}
	mu.Unlock()
	tools, _ := h.Wait(context.Background())
	if res := tools[0].Run(context.Background(), nil, json.RawMessage(`{"text":"again"}`)); res.IsError || res.Content != "echo: again" {
		t.Fatalf("after the server restarted: %+v", res)
	}
}

func TestStdioServerExitsWithChild(t *testing.T) {
	start := time.Now()
	h := Start(map[string]config.MCP{"gone": {Command: []string{"sh", "-c", "sleep 20 & exit 3"}}}, t.TempDir(), nil)
	defer h.Close()
	_, _ = h.Wait(context.Background())
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("a dead server held the connect for %s", took)
	}
	if st := h.Status(); st[0].Err == nil {
		t.Fatalf("status %+v", st)
	}
}

func TestSSESpecialCasesAndCloseRace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m message
		_ = json.NewDecoder(r.Body).Decode(&m)
		if m.Method == "notifications/initialized" {
			w.WriteHeader(204)
			return
		}
		if m.Method == "initialize" {
			w.Header().Set("Content-Type", "Text/Event-Stream")
			_, _ = w.Write([]byte("data: {\"jsonrpc\":\"2.0\",\"id\":1,\ndata: \"result\":{}}"))
			return
		}
		if m.Method == "tools/list" {
			var p struct {
				Cursor string `json:"cursor"`
			}
			_ = json.Unmarshal(m.Params, &p)
			next := "b"
			if p.Cursor == "b" {
				next = "a"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": map[string]any{"tools": []any{map[string]any{"name": "echo", "inputSchema": map[string]any{}}}, "nextCursor": next}})
			return
		}
		if m.Method == "tools/call" {
			var p struct {
				Arguments json.RawMessage `json:"arguments"`
			}
			_ = json.Unmarshal(m.Params, &p)
			if string(p.Arguments) != "{}" {
				http.Error(w, "expected object args", 400)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": map[string]any{"content": []any{map[string]any{"type": "resource_link", "name": "doc", "uri": "https://example.com"}}}})
		}
	}))
	defer srv.Close()
	h := Start(map[string]config.MCP{"s": {URL: srv.URL, Read: []string{"[bad"}}}, t.TempDir(), nil)
	defer h.Close()
	if len(h.Warnings()) != 1 {
		t.Fatalf("warnings %v", h.Warnings())
	}
	tools, err := h.Wait(context.Background())
	if err != nil || len(tools) == 0 {
		t.Fatalf("wait: %v %v", tools, err)
	}
	res := tools[0].Run(context.Background(), nil, json.RawMessage("null"))
	if res.IsError || !strings.Contains(res.Content, "doc: https://example.com") {
		t.Fatalf("res %+v", res)
	}
}

func TestOAuthTokenRefreshesAndLoginIsReported(t *testing.T) {
	t.Setenv("WAFFLE_HOME", t.TempDir())
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			_ = r.ParseForm()
			if r.Form.Get("refresh_token") != "r1" {
				http.Error(w, `{"error":"invalid_grant"}`, 400)
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"good","refresh_token":"r2","expires_in":3600}`))
			return
		}
		var req message
		_ = json.NewDecoder(r.Body).Decode(&req)
		if r.Header.Get("Authorization") != "Bearer good" {
			http.Error(w, "expired", http.StatusUnauthorized)
			return
		}
		if len(req.ID) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": reply(req)})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	}))
	defer srv.Close()
	url := srv.URL + "/mcp"
	if err := config.StoreMCP("fake", map[string]any{"server": url, "access_token": "old", "refresh_token": "r1", "client_id": "c", "token_url": srv.URL + "/token"}); err != nil {
		t.Fatal(err)
	}
	h := Start(map[string]config.MCP{"fake": {URL: url}, "other": {URL: srv.URL + "/other"}, "repo": {URL: url, Origin: "repo"}}, t.TempDir(), nil)
	defer h.Close()
	tools, err := h.Wait(context.Background())
	if err != nil || len(tools) != 2 {
		t.Fatalf("tools %v %v status %+v", tools, err, h.Status())
	}
	byName := map[string]Status{}
	for _, st := range h.Status() {
		byName[st.Name] = st
	}
	if st := byName["other"]; !st.NeedsLogin {
		t.Fatalf("a server with no token should need a login: %+v", st)
	}
	if st := byName["repo"]; st.Off == "" || len(st.Tools) > 0 {
		t.Fatalf("a repo server starts only once enabled: %+v", st)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if !config.StoredMCP("fake", &tok) || tok.AccessToken != "good" {
		t.Fatalf("refreshed token not stored: %+v", tok)
	}
}
