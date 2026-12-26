package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
)

type Memory interface {
	Remember(scope, note string) (int, error)
	Forget(scope, text string) (int, error)
	Update(scope, text, note string) error
	Recall(query, skip string) (string, error)
	Transcript(id string) (string, error)
}

type MemoryTool struct{}

func (MemoryTool) Name() string   { return "memory" }
func (MemoryTool) Effect() Effect { return Exec }
func (MemoryTool) Description() string {
	return "Change your long-term memory now, when the user asks you to remember or forget something or corrects a note. Lasting things are otherwise saved by themselves after the session. remember saves one short line; forget removes the one note that contains the text; update rewrites the one note that contains the text with the new wording. Scope user is about the person and how they work; project is about this repository."
}
func (MemoryTool) Schema() json.RawMessage {
	return schema(`"action":{"type":"string","enum":["remember","forget","update"]},"scope":{"type":"string","enum":["user","project"]},"text":{"type":"string","description":"The note to save, or for forget and update a phrase from the note"},"new":{"type":"string","description":"For update: the note's new wording"}`, "action", "scope", "text")
}

func (MemoryTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Action string `json:"action"`
		Scope  string `json:"scope"`
		Text   string `json:"text"`
		New    string `json:"new"`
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
	case "update":
		if err := env.Memory.Update(in.Scope, in.Text, in.New); err != nil {
			return Errorf("%v", err)
		}
		return Result{Content: "Updated."}
	}
	return Errorf("action must be remember, forget or update")
}

type RecallTool struct{}

func (RecallTool) Name() string   { return "recall" }
func (RecallTool) Effect() Effect { return Read }
func (RecallTool) Description() string {
	return "Search what you remember beyond the notes in your prompt: every note, the whole journal and the earlier conversations in this repository, newest first. Use it when the user refers to earlier work you do not see, such as what you decided last week, how a past bug was fixed or where a thread was left. Pass query to search, nothing to list the latest sessions and journal entries, or session with an id from the results to read that whole conversation."
}
func (RecallTool) Schema() json.RawMessage {
	return schema(`"query":{"type":"string","description":"A few distinctive words to look for"},"session":{"type":"string","description":"A session id from a search result, to read that conversation"}`)
}

func (RecallTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Query   string `json:"query"`
		Session string `json:"session"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	if env.Memory == nil {
		return Errorf("memory is not available here")
	}
	var out string
	var err error
	if in.Session != "" {
		out, err = env.Memory.Transcript(in.Session)
	} else {
		out, err = env.Memory.Recall(in.Query, filepath.Base(env.SessionDir))
	}
	if err != nil {
		return Errorf("%v", err)
	}
	return Result{Content: Clip(out)}
}
