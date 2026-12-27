package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"testing"
)

type driftingTool struct{ reads *int }

func (d driftingTool) Name() string   { return "drift" }
func (d driftingTool) Effect() Effect { return Read }
func (d driftingTool) Description() string {
	*d.reads++
	return fmt.Sprintf("read %d", *d.reads)
}
func (d driftingTool) Schema() json.RawMessage { return schema(`"x":{"type":"string"}`, "x") }
func (d driftingTool) Run(context.Context, *Env, json.RawMessage) Result {
	return Result{}
}

func TestSchemasAreFixedWhenTheSetIsBuilt(t *testing.T) {
	reads := 0
	s := NewSet(ReadTool{}, driftingTool{reads: &reads})
	first, _ := json.Marshal(s.Schemas())
	for range 3 {
		again, _ := json.Marshal(s.Schemas())
		if string(again) != string(first) {
			t.Fatalf("the schemas changed between requests:\n%s\n%s", first, again)
		}
	}
	if reads != 1 {
		t.Errorf("description read %d times", reads)
	}
}

func TestBuiltinSchemasHoldNoDate(t *testing.T) {
	date := regexp.MustCompile(`\b(19|20)\d\d[-/.]\d\d[-/.]\d\d\b|\b\d\d:\d\d\b`)
	for _, s := range NewSet(Builtin("helper")...).Schemas() {
		if m := date.FindString(s.Description + string(s.Parameters)); m != "" {
			t.Errorf("%s carries %q: the tool list must stay the same for the whole session", s.Name, m)
		}
	}
}
