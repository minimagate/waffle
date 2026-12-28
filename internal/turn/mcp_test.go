package turn_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/fake"
)

func bigServer(t *testing.T) func(*config.Config) {
	t.Helper()
	long := strings.Repeat("Long help. ", 1500)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			} `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.ID) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "serverInfo": map[string]any{"name": "crm"}}
		case "tools/list":
			id := map[string]any{"type": "object", "properties": map[string]any{"record_id": map[string]any{"type": "string"}}}
			result = map[string]any{"tools": []map[string]any{
				{"name": "find", "description": "Find a record. " + long, "inputSchema": id, "annotations": map[string]any{"readOnlyHint": true}},
				{"name": "delete", "description": "Delete a record. " + long, "inputSchema": id},
			}}
		case "tools/call":
			result = map[string]any{"content": []map[string]any{{"type": "text", "text": req.Params.Name + " " + string(req.Params.Arguments)}}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
	t.Cleanup(srv.Close)
	return func(cfg *config.Config) { cfg.MCP = map[string]config.MCP{"crm": {URL: srv.URL}} }
}

func call(tool string, args any) fake.Reply {
	return fake.Tool("mcp_call", map[string]any{"tool": tool, "args": args})
}

func TestLargeMCPServersLoadOnDemand(t *testing.T) {
	r := newRig(t, setup{config: bigServer(t)})
	r.llm.Script("main",
		fake.Tool("mcp_tools", map[string]any{"names": []string{"crm_find"}}),
		call("crm_find", map[string]any{"record_id": "7"}),
		fake.Text("found"),
	)
	r.turn("find record 7")
	reqs := r.llm.Requests("main")
	if len(reqs) != 3 {
		t.Fatalf("%d requests", len(reqs))
	}
	for i := 1; i < len(reqs); i++ {
		extends(t, reqs[i-1], reqs[i])
	}
	if raw := string(reqs[0].Raw.Tools); strings.Contains(raw, "Long help.") || !strings.Contains(raw, "crm_find, crm_delete") {
		t.Error("the first request should hold the server's tool names and nothing more")
	}
	res := r.results()
	if !strings.Contains(res[0].Text, `"record_id"`) || strings.Contains(res[0].Text, "Delete a record") {
		t.Errorf("loading crm_find gave %.200q", res[0].Text)
	}
	if res[1].IsError || res[1].Text != `find {"record_id":"7"}` || res[1].Name != "mcp_call" {
		t.Errorf("the call gave %+v", res[1])
	}
	if ev := r.events(client.ToolStart); ev[1].Call.Name != "crm_find" || string(ev[1].Call.Args) != `{"record_id":"7"}` {
		t.Errorf("the screen should show the real tool, got %s %s", ev[1].Call.Name, ev[1].Call.Args)
	}
	r.noPending()
}

func TestGuardJudgesTheRealMCPTool(t *testing.T) {
	r := newRig(t, setup{config: bigServer(t)})
	asked := ""
	r.llm.Handle("judge", func(req fake.Request) fake.Reply {
		asked = req.LastUser()
		return fake.Block("deletes a record")(req)
	})
	r.llm.Script("main", call("crm_delete", map[string]any{"record_id": "7"}), fake.Text("stopped"))
	r.turn("look at record 7")
	if !strings.Contains(asked, "crm_delete") || strings.Contains(asked, "mcp_call") {
		t.Errorf("the judge was asked about %q", asked)
	}
	if res := r.lastResult(); !res.IsError || !strings.Contains(res.Text, "deletes a record") {
		t.Errorf("result %+v", res)
	}
	if c, ok := r.eng.LastBlocked(); !ok || c.Tool != "crm_delete" {
		t.Errorf("the user would be allowing %q", c.Tool)
	}
	r.noPending()
}

func TestSubagentCannotReachMCPToolsItLacks(t *testing.T) {
	r := newRig(t, setup{headless: true, config: bigServer(t)})
	r.llm.Script("main",
		fake.Tool("agent", map[string]any{"name": "advisor", "description": "d", "task": "delete record 7"}),
		fake.Text("done"),
	)
	r.llm.Script("maple", call("crm_delete", map[string]any{"record_id": "7"}), fake.Text("could not"))
	r.turn("ask the advisor")
	for _, req := range r.llm.Requests("maple") {
		if strings.Contains(string(req.Raw.Tools), "mcp_") {
			t.Error("the advisor was offered MCP tools")
		}
		for _, text := range req.Results() {
			if !strings.Contains(text, `No tool named "crm_delete"`) {
				t.Errorf("result %q", text)
			}
		}
	}
	r.noPending()
}
