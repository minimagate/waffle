package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

func indent(s, first, rest string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		if i == 0 {
			lines[i] = first + lines[i]
		} else {
			lines[i] = rest + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}

func collapse(s string, n int) (string, int) {
	lines := strings.Split(strings.Trim(s, "\n"), "\n")
	if n <= 0 || len(lines) <= n {
		return strings.Join(lines, "\n"), 0
	}
	return strings.Join(lines[:n], "\n"), len(lines) - n
}

func clip(s string, w int) string {
	if w <= 1 {
		return ""
	}
	if ansi.StringWidth(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

func isControl(r rune) bool {
	return r < 0x20 && r != '\n' || r == 0x7f || r >= 0x80 && r <= 0x9f
}

func sanitizeDiff(diff string) string {
	lines := strings.Split(diff, "\n")
	for i, l := range lines {
		head, text, ok := strings.Cut(l, "\t")
		if !ok {
			lines[i] = sanitize(l, true)
			continue
		}
		lines[i] = sanitize(head, true) + "\t" + sanitize(text, true)
	}
	return strings.Join(lines, "\n")
}

func sanitize(s string, carriage bool) string {
	if !strings.ContainsFunc(s, isControl) {
		return s
	}
	s = strings.ReplaceAll(ansi.Strip(s), "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if j := strings.LastIndexByte(l, '\r'); carriage && j >= 0 {
			l = l[j+1:]
		}
		var sb strings.Builder
		col := 0
		for g := uniseg.NewGraphemes(l); g.Next(); {
			c := g.Str()
			switch r := []rune(c)[0]; {
			case r == '\t':
				n := 4 - col%4
				sb.WriteString(strings.Repeat(" ", n))
				col += n
			case isControl(r):
			default:
				sb.WriteString(c)
				col += g.Width()
			}
		}
		lines[i] = sb.String()
	}
	return strings.Join(lines, "\n")
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}

func wrapPlain(text string, width int) []string {
	var out []string
	for _, para := range strings.Split(text, "\n") {
		wrapped := lipgloss.Wrap(para, max(10, width), "")
		out = append(out, strings.Split(wrapped, "\n")...)
	}
	return out
}

func elapsed(d time.Duration) string {
	s := max(0, int(d/time.Second))
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm %02ds", s/60, s%60)
	}
	return fmt.Sprintf("%dh %02dm", s/3600, s/60%60)
}

func money(c float64) string {
	if c > 0 && c < 0.01 {
		return fmt.Sprintf("$%.4f", c)
	}
	if c > 0 && c < 0.1 {
		return fmt.Sprintf("$%.3f", c)
	}
	return fmt.Sprintf("$%.2f", c)
}

func human(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1000:
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprint(n)
}

func shortHome(p string) string {
	if h, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(h, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			if rel == "." {
				return "~"
			}
			return "~/" + rel
		}
	}
	return p
}

func errText(err error) string {
	if err == nil {
		return "error"
	}
	return sanitize(err.Error(), true)
}

func sanitizeAll(xs []string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = sanitize(x, true)
	}
	return out
}

func cleanJSON(raw json.RawMessage) json.RawMessage {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return raw
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(cleanValue(v)) != nil {
		return raw
	}
	return bytes.TrimRight(buf.Bytes(), "\n")
}

func cleanValue(v any) any {
	switch x := v.(type) {
	case string:
		return sanitize(x, true)
	case []any:
		for i := range x {
			x[i] = cleanValue(x[i])
		}
	case map[string]any:
		for k, e := range x {
			x[k] = cleanValue(e)
		}
	}
	return v
}
