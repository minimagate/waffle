package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type SkillInfo struct {
	Name        string
	Description string
	Dir         string
}

type Skills interface {
	All() []SkillInfo
	Load(name string) (body string, dir string, err error)
}

type SkillListTool struct{}

func (SkillListTool) Name() string   { return "skill_list" }
func (SkillListTool) Effect() Effect { return Read }
func (SkillListTool) Description() string {
	return "List every skill, including on-demand ones not in the prompt, with its description. Optional query filters by words in the name or description."
}
func (SkillListTool) Schema() json.RawMessage {
	return schema(`"query":{"type":"string"}`)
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
	return schema(`"name":{"type":"string"}`, "name")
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
