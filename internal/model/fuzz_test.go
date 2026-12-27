package model

import (
	"encoding/json"
	"testing"
)

func FuzzRepairJSON(f *testing.F) {
	for _, s := range []string{`{"path": "a.go"}`, "```json\n{\"a\": [1, 2,\n```", `{"content": "line\`, `{"a": {"b": [1, {"c": "d"`, `[,]`, ``} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got, ok := RepairJSON(s)
		if !json.Valid(got) {
			t.Fatalf("RepairJSON(%q) returned invalid JSON %q", s, got)
		}
		if json.Valid([]byte(s)) && !ok {
			t.Fatalf("RepairJSON(%q) rejected valid JSON", s)
		}
	})
}
