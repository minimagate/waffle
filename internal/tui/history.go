package tui

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const (
	historyLimit = 1000
	historyEntry = 16 << 10
)

type history struct {
	path  string
	items []string
	idx   int
	draft string
}

func loadHistory(dir string) history {
	h := history{path: filepath.Join(dir, "history.jsonl")}
	if f, err := os.Open(h.path); err == nil {
		r := bufio.NewReader(f)
		for {
			line, err := r.ReadBytes('\n')
			var s string
			if len(line) <= 4*historyEntry && json.Unmarshal(line, &s) == nil && s != "" {
				h.items = append(h.items, s)
			}
			if err != nil {
				break
			}
		}
		f.Close()
	}
	if len(h.items) > historyLimit {
		h.items = h.items[len(h.items)-historyLimit:]
	}
	h.idx = len(h.items)
	return h
}

func (h *history) add(s string) {
	if s == "" || (len(h.items) > 0 && h.items[len(h.items)-1] == s) {
		h.idx = len(h.items)
		return
	}
	h.items = append(h.items, s)
	h.idx = len(h.items)
	_ = os.MkdirAll(filepath.Dir(h.path), 0o755)
	f, err := os.OpenFile(h.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(s)
	_, _ = f.Write(append(b, '\n'))
}

func (h *history) step(delta int, current string) (string, bool) {
	if h.idx == len(h.items) {
		h.draft = current
	}
	next := h.idx + delta
	if next < 0 || next > len(h.items) {
		return "", false
	}
	h.idx = next
	if next == len(h.items) {
		return h.draft, true
	}
	return h.items[next], true
}

func (h *history) find(q string, skip int) string {
	if q == "" {
		return ""
	}
	q = strings.ToLower(q)
	for i := len(h.items) - 1; i >= 0; i-- {
		if strings.Contains(strings.ToLower(h.items[i]), q) {
			if skip == 0 {
				return h.items[i]
			}
			skip--
		}
	}
	return ""
}

type search struct {
	on    bool
	query string
	skip  int
}
