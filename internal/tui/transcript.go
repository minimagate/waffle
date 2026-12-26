package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

type block func(width int) string

type printedMsg struct{}

type reflowMsg int

const reflowDelay = 150 * time.Millisecond

const clearAll = "\x1b[H\x1b[2J\x1b[3J"

type transcript struct {
	blocks   []block
	queue    []block
	printing bool
	prints   int
	width    int
	gen      int
	blank    bool
}

func (t *transcript) add(b block) { t.queue = append(t.queue, b) }

func (t *transcript) printed() {
	t.printing = false
	t.prints++
}

func (t *transcript) parity() string { return strings.Repeat("\x1b[m", t.prints%2) }

func (t *transcript) flush(width int) tea.Cmd {
	if t.printing || t.blank || len(t.queue) == 0 {
		return nil
	}
	if t.width == 0 {
		t.width = width
	}
	text := render(t.queue, width)
	t.blocks = append(t.blocks, t.queue...)
	t.queue = nil
	return t.println(text)
}

func (t *transcript) resized(width int) tea.Cmd {
	t.gen++
	if t.width == 0 || (width == t.width && !t.blank) {
		return nil
	}
	gen := t.gen
	settle := tea.Tick(reflowDelay, func(time.Time) tea.Msg { return reflowMsg(gen) })
	t.blank = true
	return tea.Batch(clearScreen(), settle)
}

func (t *transcript) forceReflow(width int) tea.Cmd {
	if t.width == 0 || len(t.blocks)+len(t.queue) == 0 {
		return nil
	}
	t.gen++
	t.blank = true
	return t.reflow(reflowMsg(t.gen), width)
}

func (t *transcript) reflow(gen reflowMsg, width int) tea.Cmd {
	if int(gen) != t.gen || (width == t.width && !t.blank) {
		return nil
	}
	if t.printing {
		return tea.Tick(reflowDelay, func(time.Time) tea.Msg { return gen })
	}
	t.blocks = append(t.blocks, t.queue...)
	t.queue = nil
	t.width = width
	t.blank = false
	return tea.Sequence(clearScreen(), t.println(render(t.blocks, width)))
}

func clearScreen() tea.Cmd {
	return tea.Sequence(
		tea.Raw(clearAll),
		tea.Tick(20*time.Millisecond, func(time.Time) tea.Msg { return nil }),
		tea.ClearScreen,
	)
}

func (t *transcript) println(text string) tea.Cmd {
	t.printing = true
	return tea.Sequence(tea.Println(text), func() tea.Msg { return printedMsg{} })
}

func render(blocks []block, width int) string {
	out := make([]string, len(blocks))
	for i, b := range blocks {
		out[i] = b(width)
	}
	return strings.Join(out, "\n\n") + "\n"
}
