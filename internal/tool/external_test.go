package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type remote struct {
	name string
	size int
}

func (r remote) Name() string        { return "crm_" + r.name }
func (r remote) Effect() Effect      { return Exec }
func (r remote) Source() string      { return "crm" }
func (r remote) Description() string { return "Does " + r.name + ". " + strings.Repeat("x", r.size) }
func (r remote) Schema() json.RawMessage {
	return schema(`"`+r.name+`_id":{"type":"string"}`, r.name+"_id")
}
func (r remote) Run(context.Context, *Env, json.RawMessage) Result { return Result{Content: r.name} }

func offered(s *Set) string {
	var out []string
	for _, x := range s.Schemas() {
		out = append(out, x.Name)
	}
	return strings.Join(out, " ")
}

func TestLargeServersAreOfferedByName(t *testing.T) {
	small := NewSet(ReadTool{}, remote{"find", 100}, remote{"save", 100})
	if got := offered(small); got != "read crm_find crm_save" {
		t.Fatalf("a small server should be sent whole, got %q", got)
	}
	big := NewSet(ReadTool{}, remote{"find", 15000}, remote{"save", 15000})
	if got := offered(big); got != "read mcp_tools mcp_call" {
		t.Fatalf("a large server should be sent by name, got %q", got)
	}
	if d := big.Schemas()[1].Description; !strings.HasSuffix(d, "\ncrm: crm_find, crm_save") {
		t.Fatalf("the names are missing: %q", d)
	}
	if _, ok := big.Get("crm_save"); !ok || len(big.List()) != 3 {
		t.Fatal("the real tools must stay in the set")
	}
	if got := offered(big.Only([]string{"read", "crm_find"})); got != "read crm_find" {
		t.Fatalf("one tool fits whole, got %q", got)
	}
	if got := offered(big.Without("crm_find", "crm_save")); got != "read" {
		t.Fatalf("no server tools left, got %q", got)
	}
}

func TestMCPToolsShowsWholeSchemas(t *testing.T) {
	var tools []Tool
	var names []string
	for i := range 5 {
		r := remote{fmt.Sprintf("t%d", i), 25000}
		tools, names = append(tools, r), append(names, r.Name())
	}
	show, _ := NewSet(tools...).Get("mcp_tools")
	run := func(names ...string) Result {
		in, _ := json.Marshal(map[string]any{"names": names})
		return show.Run(context.Background(), nil, in)
	}
	res := run(append(names, "crm_nope")...)
	if res.IsError || !strings.Contains(res.Content, `"t1_id"`) || strings.Contains(res.Content, `"t2_id"`) {
		t.Fatalf("expected the first two tools whole, got %d characters, error %v", len(res.Content), res.IsError)
	}
	for _, want := range []string{"ask again for: crm_t2, crm_t3, crm_t4.", "No MCP tool named: crm_nope."} {
		if !strings.Contains(res.Content, want) {
			t.Errorf("missing %q", want)
		}
	}
	if res := run("crm_nope"); !res.IsError {
		t.Error("nothing found should be an error")
	}
}

func TestUnwrap(t *testing.T) {
	for _, c := range []struct{ name, in, tool, args string }{
		{"mcp_call", `{"tool":"crm_find","args":{"id":"7"}}`, "crm_find", `{"id":"7"}`},
		{"mcp_call", `{"tool":"crm_find","args":"{\"id\":\"7\"}"}`, "crm_find", `{"id":"7"}`},
		{"mcp_call", `{"tool":"crm_find"}`, "crm_find", `{}`},
		{"mcp_call", `{"args":{}}`, "mcp_call", `{"args":{}}`},
		{"read", `{"tool":"bash","args":{}}`, "read", `{"tool":"bash","args":{}}`},
	} {
		if name, args := Unwrap(c.name, json.RawMessage(c.in)); name != c.tool || string(args) != c.args {
			t.Errorf("%s %s became %s %s", c.name, c.in, name, args)
		}
	}
}
