package agent

import "testing"

func TestGetForgivesTheDisplayName(t *testing.T) {
	c := &Catalog{defs: map[string]Definition{"scout": {Name: "scout"}, "code-reviewer": {Name: "code-reviewer"}}}
	for in, want := range map[string]string{"scout": "scout", "Scout": "scout", " @scout ": "scout", "SCOUT": "scout", "Code reviewer": "code-reviewer"} {
		d, ok := c.Get(in)
		if !ok || d.Name != want {
			t.Errorf("Get(%q) = %q, %v", in, d.Name, ok)
		}
	}
	for _, in := range []string{"Second Opinion", "", "scouts"} {
		if _, ok := c.Get(in); ok {
			t.Errorf("Get(%q) found an agent", in)
		}
	}
}
