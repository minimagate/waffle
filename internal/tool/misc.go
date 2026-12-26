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
	return "Load a skill's instructions by name. Load a skill before work that matches its description, then follow it."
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

type AgentTool struct{}

func (AgentTool) Name() string   { return "agent" }
func (AgentTool) Effect() Effect { return Agent }
func (AgentTool) Description() string {
	return "Run a subagent by name with a self-contained task. It works on its own and only its final answer comes back. Give it every fact it needs: it does not see this conversation unless it is a fork."
}
func (AgentTool) Schema() json.RawMessage {
	return Schema(`"name":{"type":"string"},"task":{"type":"string"}`, "name", "task")
}

func (AgentTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Name string `json:"name"`
		Task string `json:"task"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	if env.RunAgent == nil {
		return Errorf("subagents are not available here")
	}
	out, err := env.RunAgent(ctx, in.Name, in.Task)
	if err != nil {
		return Errorf("%v", err)
	}
	return Result{Content: Clip(out)}
}
