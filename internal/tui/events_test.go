package tui

import (
	"strings"
	"testing"

	"github.com/minimagate/waffle/internal/client"
)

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

func TestDuplicateIDsAndFencesAndShortHome(t *testing.T) {
	l := liveTurn{tools: map[string]*client.Call{}, agents: map[string]*liveAgent{}}
	l.order = addUniqueID(l.order, "c1")
	l.order = addUniqueID(l.order, "c1")
	if len(l.order) != 1 {
		t.Fatalf("duplicate order entry: %v", l.order)
	}
	l.dropTool("c1")
	if len(l.order) != 0 {
		t.Fatalf("leftover order entry: %v", l.order)
	}
	m := &model{th: newTheme(true), live: liveTurn{tools: map[string]*client.Call{}, agents: map[string]*liveAgent{}}, titles: map[string]string{}, sent: map[string][]string{}}
	m.recordSent("a\tb", "pasted")
	if raw, ok := m.popSent("a   b"); !ok || raw != "pasted" {
		t.Fatalf("sanitized m.sent lookup failed: %q %v", raw, ok)
	}
	m.live.stream.WriteString("````md\n\n```\ncode\n```\n\n````\n\n")
	m.printParagraphs()
	if m.live.stream.Len() != 0 {
		t.Fatalf("nested fence split prematurely: %q", m.live.stream.String())
	}
	m.live.stream.WriteString("~~~sh\n\necho hi\n")
	m.printParagraphs()
	if !strings.Contains(m.live.stream.String(), "echo hi") {
		t.Fatalf("tilde fence split prematurely: %q", m.live.stream.String())
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := shortHome(home); got != "~" {
		t.Fatalf("shortHome(home) = %q, want ~", got)
	}
	if out := shimmerBetween("e\u0301x", m.introAt, m.th.shimmer, m.th.glint); !strings.Contains(out, "e\u0301") {
		t.Fatalf("shimmer split combining grapheme: %q", out)
	}
}
