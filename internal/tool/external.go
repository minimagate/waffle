package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/minimagate/waffle/internal/model"
)

const (
	mcpCall     = "mcp_call"
	directLimit = 20000
	detailLimit = 60000
)

type MCPToolsTool struct{ external []Tool }

func (MCPToolsTool) Name() string   { return "mcp_tools" }
func (MCPToolsTool) Effect() Effect { return Read }
func (t MCPToolsTool) Description() string {
	var sb strings.Builder
	sb.WriteString("Show the description and input schema of MCP server tools by their exact names. Load the ones a task needs, together, before their first use, then run each with mcp_call. The tools:")
	source := ""
	for _, x := range t.external {
		if Source(x) != source {
			source = Source(x)
			fmt.Fprintf(&sb, "\n%s: %s", source, x.Name())
			continue
		}
		sb.WriteString(", " + x.Name())
	}
	return sb.String()
}
func (MCPToolsTool) Schema() json.RawMessage {
	return schema(`"names":{"type":"array","items":{"type":"string"}}`, "names")
}

func (t MCPToolsTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Names []string `json:"names"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	byName := map[string]Tool{}
	for _, x := range t.external {
		byName[x.Name()] = x
	}
	var sb strings.Builder
	var missing, left []string
	shown := 0
	for _, n := range in.Names {
		x, ok := byName[n]
		if !ok {
			missing = append(missing, n)
			continue
		}
		detail := fmt.Sprintf("## %s\n%s\n\nInput schema: %s\n\n", n, x.Description(), x.Schema())
		if shown > 0 && sb.Len()+len(detail) > detailLimit {
			left = append(left, n)
			continue
		}
		sb.WriteString(detail)
		shown++
	}
	if len(left) > 0 {
		fmt.Fprintf(&sb, "Too long to show together; ask again for: %s.\n", strings.Join(left, ", "))
	}
	if len(missing) > 0 {
		fmt.Fprintf(&sb, "No MCP tool named: %s.\n", strings.Join(missing, ", "))
	}
	if shown == 0 {
		return Errorf("%sGive names from the list in this tool's description.", sb.String())
	}
	return Result{Content: sb.String()}
}

type MCPCallTool struct{}

func (MCPCallTool) Name() string   { return mcpCall }
func (MCPCallTool) Effect() Effect { return Exec }
func (MCPCallTool) Description() string {
	return "Run one MCP server tool by its exact name, with args matching the input schema mcp_tools shows for it."
}
func (MCPCallTool) Schema() json.RawMessage {
	return schema(`"tool":{"type":"string"},"args":{"type":"object","description":"The tool's own arguments"}`, "tool", "args")
}

func (MCPCallTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	return Errorf("mcp_call needs tool, the exact name of an MCP tool, and args, an object")
}

func Unwrap(name string, input json.RawMessage) (string, json.RawMessage) {
	var in struct {
		Tool string          `json:"tool"`
		Args json.RawMessage `json:"args"`
	}
	if name != mcpCall || json.Unmarshal(input, &in) != nil || in.Tool == "" {
		return name, input
	}
	var text string
	if json.Unmarshal(in.Args, &text) == nil && json.Valid([]byte(text)) {
		in.Args = json.RawMessage(text)
	}
	if len(in.Args) == 0 || string(in.Args) == "null" {
		in.Args = json.RawMessage("{}")
	}
	return in.Tool, in.Args
}

func offer(tools []Tool) (schemas []model.ToolSchema, extra []Tool) {
	var external []Tool
	var remote []model.ToolSchema
	size := 0
	for _, t := range tools {
		s := model.ToolSchema{Name: t.Name(), Description: t.Description(), Parameters: t.Schema()}
		if Source(t) == "" {
			schemas = append(schemas, s)
			continue
		}
		external, remote = append(external, t), append(remote, s)
		size += len(s.Name) + len(s.Description) + len(s.Parameters)
	}
	if len(external) == 0 {
		return schemas, nil
	}
	extra = []Tool{MCPToolsTool{external: external}, MCPCallTool{}}
	if size <= directLimit {
		return append(schemas, remote...), extra
	}
	for _, t := range extra {
		schemas = append(schemas, model.ToolSchema{Name: t.Name(), Description: t.Description(), Parameters: t.Schema()})
	}
	return schemas, extra
}
