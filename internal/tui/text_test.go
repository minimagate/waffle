package tui

import (
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/michelangelogubinelli/waffle/internal/client"
)

func TestSanitizeKeepsTerminalSafe(t *testing.T) {
	for in, want := range map[string]string{
		"ok\x1b]52;c;cGF3bmVk\x07 done": "ok done",
		"clear\x1b[2Jme":                "clearme",
		"10%\r50%\r100%\nnext":          "100%\nnext",
		"a\tb":                          "a   b",
		"crlf\r\nline":                  "crlf\nline",
		"bell\x07 and \x9b c1":          "bell and 1",
	} {
		if got := sanitize(in, true); got != want {
			t.Errorf("sanitize(%q) = %q, want %q", in, got, want)
		}
	}
	if got := sanitize("abc\r", false); got != "abc" {
		t.Errorf("a streamed delta keeps its text: %q", got)
	}
}

func TestClipCountsCells(t *testing.T) {
	for _, s := range []string{"日本語のテキストがとても長い", "❤️❤️❤️❤️❤️❤️❤️❤️", "plain ascii text that is long"} {
		if got := clip(s, 10); ansi.StringWidth(got) > 10 {
			t.Errorf("clip(%q, 10) is %d cells wide", s, ansi.StringWidth(got))
		}
	}
}

func TestDiffHighlightCarriesStateAcrossRows(t *testing.T) {
	m := &model{th: newTheme(true)}
	rows := []diffRow{
		{kind: ' ', num: "1", text: "package pantry"},
		{kind: '+', num: "2", text: "/* Restock adds n items."},
		{kind: '+', num: "3", text: "   It returns ErrInvalidQty when n <= 0. */"},
		{kind: '-', num: "2", text: "var x = `raw"},
		{kind: '-', num: "3", text: "still raw`"},
	}
	spans := m.highlightRows("pantry.go", rows)
	colour := func(row int) []color.Color {
		var out []color.Color
		for _, sp := range spans[row] {
			if strings.TrimSpace(sp.text) != "" {
				out = append(out, sp.fg)
			}
		}
		return out
	}
	first, second := colour(1), colour(2)
	if len(second) != 1 || len(first) != 1 || second[0] != first[0] {
		t.Errorf("the comment's second line is not coloured as a comment: %v then %v", first, second)
	}
	if raw := colour(4); len(raw) != 1 {
		t.Errorf("the raw string's second line split into %d colours", len(raw))
	}
}

func TestRecapWordsDropBackticks(t *testing.T) {
	words := recapWords("You were fixing `take and add` in `pantry.go`.")
	var code []string
	for _, w := range words {
		if strings.Contains(w.text, "`") {
			t.Fatalf("a backtick survived: %q", w.text)
		}
		if w.code {
			code = append(code, w.text)
		}
	}
	if strings.Join(code, " ") != "take and add pantry.go" {
		t.Errorf("code words %v", code)
	}
	if last := words[len(words)-1]; last.text != "." || !last.glue {
		t.Errorf("the period must stay attached: %+v", last)
	}
	for _, line := range wrapWords(words, 12) {
		width := -1
		for _, w := range line {
			width += 1 + ansi.StringWidth(w.text)
		}
		if width > 12 && len(line) > 1 {
			t.Errorf("line too wide: %v", line)
		}
	}
}

func TestCleanKeepsDiffColumns(t *testing.T) {
	ev := clean(client.Event{Kind: client.ToolEnd, Result: &client.Result{Diff: " 3\tfunc Take() {\n+4\t\treturn \x1b[2J1\n"}})
	rows := parseDiff(ev.Result.Diff)
	if len(rows) != 2 || rows[0].num != "3" || rows[1].num != "4" || rows[1].text != "    return 1" {
		t.Errorf("rows %+v", rows)
	}
}

func TestCleanStripsEscapesFromArgs(t *testing.T) {
	ev := clean(client.Event{Kind: client.ToolStart, Call: &client.Call{Name: "todo", Args: json.RawMessage(`{"items":[{"text":"Fix \u001b]52;c;cGF3bmVk\u0007 <a> & b"}]}`)}})
	if got := string(ev.Call.Args); got != `{"items":[{"text":"Fix  <a> & b"}]}` {
		t.Errorf("args %s", got)
	}
}

func TestHistorySkipsHugeLines(t *testing.T) {
	dir := t.TempDir()
	huge, _ := json.Marshal(strings.Repeat("x", 5<<20))
	body := "\"before\"\n" + string(huge) + "\n\"after\"\n"
	if err := os.WriteFile(filepath.Join(dir, "history.jsonl"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if h := loadHistory(dir); len(h.items) != 2 || h.items[1] != "after" {
		t.Errorf("items %d", len(h.items))
	}
}
