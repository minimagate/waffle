package tui

import "testing"

func TestFreeHueTakesLowestUnused(t *testing.T) {
	l := liveTurn{agents: map[string]*liveAgent{}}
	if h := l.freeHue(4); h != 0 {
		t.Fatalf("first agent got hue %d, want 0", h)
	}
	l.agents["a"] = &liveAgent{hue: 0}
	l.agents["b"] = &liveAgent{hue: 2}
	if h := l.freeHue(4); h != 1 {
		t.Fatalf("got hue %d, want the freed 1", h)
	}
	l.agents["c"] = &liveAgent{hue: 1}
	if h := l.freeHue(4); h != 3 {
		t.Fatalf("got hue %d, want 3", h)
	}
}

func TestFreeHueLoopsAfterFour(t *testing.T) {
	l := liveTurn{agents: map[string]*liveAgent{}}
	want := []int{0, 1, 2, 3, 0, 1, 2, 3, 0}
	for i, w := range want {
		h := l.freeHue(4)
		if h != w {
			t.Fatalf("agent %d got hue %d, want %d", i, h, w)
		}
		l.agents[string(rune('a'+i))] = &liveAgent{hue: h}
	}
	delete(l.agents, "c")
	delete(l.agents, "g")
	if h := l.freeHue(4); h != 2 {
		t.Fatalf("got hue %d, want the freed 2", h)
	}
}

func TestAgentHuesSkipLightBlueAndPink(t *testing.T) {
	for _, p := range []palette{darkPalette, lightPalette} {
		hues := p.agentHues()
		if len(hues) != 4 {
			t.Fatalf("got %d agent hues, want 4", len(hues))
		}
		for _, h := range hues {
			if h == p.syntax.kind || h == p.syntax.number {
				t.Fatalf("agent hues include %s", h)
			}
		}
	}
}
