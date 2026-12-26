package tool

import (
	"context"
	"encoding/json"
	"fmt"
)

type AgentTool struct {
	Names []string
}

func (AgentTool) Name() string   { return "agent" }
func (AgentTool) Effect() Effect { return Agent }
func (AgentTool) Description() string {
	return "Send one of the agents listed in the system prompt off with a self-contained task. It starts with none of this conversation, so the task must carry every fact it needs: the goal, the repository and paths, what is already known, what to leave alone and what to bring back. In the interactive app it runs in the background: this call returns at once, and its final answer comes to you as a message when it finishes. To run several at once, make several agent calls in one reply."
}
func (a AgentTool) Schema() json.RawMessage {
	name := `"name":{"type":"string","description":"The agent's name exactly as listed, such as scout, not a capitalised or made-up name"}`
	if len(a.Names) > 0 {
		enum, _ := json.Marshal(a.Names)
		name = fmt.Sprintf(`"name":{"type":"string","enum":%s,"description":"The agent's name exactly as listed"}`, enum)
	}
	return schema(name+`,"description":{"type":"string","description":"What it is doing, in 3 to 6 words, shown to the user"},"task":{"type":"string","description":"The complete, self-contained brief"}`, "name", "description", "task")
}

func (AgentTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	if env.Agent == nil {
		return Errorf("a subagent cannot start another subagent")
	}
	return env.Agent(ctx, input)
}
