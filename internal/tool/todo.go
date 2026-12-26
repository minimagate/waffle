package tool

import (
	"context"
	"encoding/json"
	"fmt"
)

type TodoItem struct {
	Text   string `json:"text"`
	Status string `json:"status"`
}

type TodoTool struct{}

func (TodoTool) Name() string   { return "todo" }
func (TodoTool) Effect() Effect { return Read }
func (TodoTool) Description() string {
	return "Keep a short checklist for work of three or more steps; the user sees it. Send the whole list every time, with exactly one item active while you work and items marked done as soon as they are. Skip it for quick tasks."
}
func (TodoTool) Schema() json.RawMessage {
	return schema(`"items":{"type":"array","items":{"type":"object","properties":{"text":{"type":"string"},"status":{"type":"string","enum":["pending","active","done"]}},"required":["text","status"],"additionalProperties":false}}`, "items")
}

func (TodoTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Items []TodoItem `json:"items"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	done := 0
	for _, it := range in.Items {
		switch it.Status {
		case "done":
			done++
		case "pending", "active":
		default:
			return Errorf("item %q: status must be pending, active or done", it.Text)
		}
	}
	return Result{Content: fmt.Sprintf("Checklist updated: %d of %d done.", done, len(in.Items))}
}
