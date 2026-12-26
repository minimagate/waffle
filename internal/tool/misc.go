package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type SkillListTool struct{}

func (SkillListTool) Name() string   { return "skill_list" }
func (SkillListTool) Effect() Effect { return Read }
func (SkillListTool) Description() string {
	return "List every skill, including on-demand ones not in the prompt, with its description. Optional query filters by words in the name or description."
}
func (SkillListTool) Schema() json.RawMessage {
	return Schema(`"query":{"type":"string"}`)
}

func (SkillListTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Query string `json:"query"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	if env.Skills == nil {
		return Result{Content: "No skills."}
	}
	words := strings.Fields(strings.ToLower(in.Query))
	var sb strings.Builder
	n := 0
	for _, s := range env.Skills.All() {
		hay := strings.ToLower(s.Name + " " + s.Description)
		ok := true
		for _, w := range words {
			if !strings.Contains(hay, w) {
				ok = false
			}
		}
		if ok {
			fmt.Fprintf(&sb, "- %s: %s\n", s.Name, s.Description)
			n++
		}
	}
	if n == 0 {
		return Result{Content: "No skill matches."}
	}
	return Result{Content: sb.String()}
}

type SkillLoadTool struct{}

func (SkillLoadTool) Name() string   { return "skill_load" }
func (SkillLoadTool) Effect() Effect { return Read }
func (SkillLoadTool) Description() string {
	return "Load a skill's instructions by its exact name, as listed in the system prompt or by skill_list. Load a skill before work that matches its description, then follow it."
}
func (SkillLoadTool) Schema() json.RawMessage {
	return Schema(`"name":{"type":"string"}`, "name")
}

func (SkillLoadTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	if env.Skills == nil {
		return Errorf("no skills")
	}
	body, dir, err := env.Skills.Load(in.Name)
	if err != nil {
		return Errorf("%v", err)
	}
	return Result{Content: fmt.Sprintf("Skill %s, folder %s (relative links in it resolve there):\n\n%s", in.Name, dir, body)}
}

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
	return Schema(name+`,"description":{"type":"string","description":"What it is doing, in 3 to 6 words, shown to the user"},"task":{"type":"string","description":"The complete, self-contained brief"}`, "name", "description", "task")
}

func (AgentTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	if env.Agent == nil {
		return Errorf("a subagent cannot start another subagent")
	}
	return env.Agent(ctx, input)
}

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
	return Schema(`"items":{"type":"array","items":{"type":"object","properties":{"text":{"type":"string"},"status":{"type":"string","enum":["pending","active","done"]}},"required":["text","status"],"additionalProperties":false}}`, "items")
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

type MemoryTool struct{}

func (MemoryTool) Name() string   { return "memory" }
func (MemoryTool) Effect() Effect { return Exec }
func (MemoryTool) Description() string {
	return "Change your long-term memory now, when the user asks you to remember or forget something or corrects a note. Lasting things are otherwise saved by themselves after the session. remember saves one short line; forget removes the one note that contains the text. Scope user is about the person and how they work; project is about this repository."
}
func (MemoryTool) Schema() json.RawMessage {
	return Schema(`"action":{"type":"string","enum":["remember","forget"]},"scope":{"type":"string","enum":["user","project"]},"text":{"type":"string"}`, "action", "scope", "text")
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
