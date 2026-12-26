package tool

import (
	"context"
	"encoding/json"
	"fmt"
)

type Memory interface {
	Remember(scope, note string) (int, error)
	Forget(scope, text string) (int, error)
}

type MemoryTool struct{}

func (MemoryTool) Name() string   { return "memory" }
func (MemoryTool) Effect() Effect { return Exec }
func (MemoryTool) Description() string {
	return "Change your long-term memory now, when the user asks you to remember or forget something or corrects a note. Lasting things are otherwise saved by themselves after the session. remember saves one short line; forget removes the one note that contains the text. Scope user is about the person and how they work; project is about this repository."
}
func (MemoryTool) Schema() json.RawMessage {
	return schema(`"action":{"type":"string","enum":["remember","forget"]},"scope":{"type":"string","enum":["user","project"]},"text":{"type":"string"}`, "action", "scope", "text")
}

func (MemoryTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Action string `json:"action"`
		Scope  string `json:"scope"`
		Text   string `json:"text"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	if env.Memory == nil {
		return Errorf("memory is not available here")
	}
	switch in.Action {
	case "remember":
		n, err := env.Memory.Remember(in.Scope, in.Text)
		if err != nil {
			return Errorf("%v", err)
		}
		return Result{Content: fmt.Sprintf("Saved. %d notes in %s memory.", n, in.Scope)}
	case "forget":
		n, err := env.Memory.Forget(in.Scope, in.Text)
		if err != nil {
			return Errorf("%v", err)
		}
		if n == 0 {
			return Result{Content: "No note matched."}
		}
		return Result{Content: "Forgot it."}
	}
	return Errorf("action must be remember or forget")
}
