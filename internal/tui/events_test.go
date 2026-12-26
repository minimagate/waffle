package tui

import "testing"

func TestFreeHueTakesLowestUnused(t *testing.T) {
	l := liveTurn{agents: map[string]*liveAgent{}}
	if h := l.freeHue(); h != 0 {
		t.Fatalf("first agent got hue %d, want 0", h)
	}
	l.agents["a"] = &liveAgent{hue: 0}
	l.agents["b"] = &liveAgent{hue: 2}
	if h := l.freeHue(); h != 1 {
		t.Fatalf("got hue %d, want the freed 1", h)
	}
	l.agents["c"] = &liveAgent{hue: 1}
	if h := l.freeHue(); h != 3 {
		t.Fatalf("got hue %d, want 3", h)
	}
}
