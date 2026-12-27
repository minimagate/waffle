package turn

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestLatestKeepsItsStartAsTheSessionGrows(t *testing.T) {
	if got := latest("short", 10); got != "short" {
		t.Errorf("short text: %q", got)
	}
	s := strings.Repeat("ab€ ", 30000)
	starts := map[int]bool{}
	for grow := 0; grow < 40; grow++ {
		got := latest(s, 40000)
		body := strings.TrimPrefix(got, "…")
		if len(body) > 40000 || len(body) < 20000-4 || !utf8.ValidString(got) || !strings.HasSuffix(s, body) {
			t.Fatalf("window of %d bytes from %d", len(body), len(s))
		}
		starts[len(s)-len(body)] = true
		s += strings.Repeat("x", 1000)
	}
	if len(starts) > 3 {
		t.Errorf("the window moved %d times while the session grew by 40000 bytes", len(starts)-1)
	}
}
