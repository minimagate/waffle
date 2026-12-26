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
	"testing"

	"github.com/michelangelogubinelli/waffle/internal/config"
	"github.com/michelangelogubinelli/waffle/internal/tool"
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
	h := Start(map[string]config.MCP{"fake": {Command: []string{self}, Env: map[string]string{"WAFFLE_FAKE_MCP": "1"}}}, t.TempDir())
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
	h := Start(map[string]config.MCP{"fake": {URL: srv.URL, KeyEnv: "FAKE_KEY"}}, t.TempDir())
	defer h.Close()
	check(t, h)
}

func TestFilterAndFailure(t *testing.T) {
	self, _ := os.Executable()
	h := Start(map[string]config.MCP{
		"fake":   {Command: []string{self}, Env: map[string]string{"WAFFLE_FAKE_MCP": "1"}, Tools: []string{"echo"}, Read: []string{"ec*"}},
		"broken": {Command: []string{"/nonexistent/server"}},
	}, t.TempDir())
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
