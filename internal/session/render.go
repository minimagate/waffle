package session

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/minimagate/waffle/internal/model"
)

func Render(msgs []model.Message, results int) string {
	var sb strings.Builder
	for _, m := range msgs {
		for _, b := range m.Blocks {
			switch {
			case b.Type == model.Text && m.Role == model.Assistant:
				fmt.Fprintf(&sb, "[assistant] %s\n\n", b.Text)
			case b.Said():
				fmt.Fprintf(&sb, "[user] %s\n\n", b.Text)
			case b.Type == model.Text && b.Path != "":
				fmt.Fprintf(&sb, "[user attached %s]\n\n", filepath.Base(b.Path))
			case b.Type == model.Text && results > 0:
				fmt.Fprintf(&sb, "[waffle] %s\n\n", Clip(b.Text, results))
			case b.Type == model.ToolCall:
				fmt.Fprintf(&sb, "[call] %s %s\n", b.Name, Clip(string(b.Args), 300))
			case b.Type == model.ToolResult && results > 0:
				fmt.Fprintf(&sb, "[result] %s\n\n", Clip(b.Text, results))
			}
		}
	}
	return sb.String()
}

func Clip(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	head, tail := boundary(s, n*2/3), boundary(s, len(s)-(n-n*2/3))
	if head >= tail {
		return s[:head] + "…"
	}
	return s[:head] + fmt.Sprintf(" […%d characters…] ", tail-head) + s[tail:]
}

func boundary(s string, i int) int {
	for i > 0 && i < len(s) && !utf8.RuneStart(s[i]) {
		i--
	}
	return i
}
