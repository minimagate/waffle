package tui

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/michelangelogubinelli/waffle/internal/client"
	"github.com/michelangelogubinelli/waffle/internal/session"
)

type menuItem struct {
	label  string
	insert string
	hint   string
}

type menu struct {
	items []menuItem
	sel   int
	word  string
}

type pickItem struct {
	label   string
	hint    string
	value   string
	current bool
}

type picker struct {
	title  string
	items  []pickItem
	sel    int
	onPick func(pickItem) tea.Cmd
}

var commandHints = map[string]string{
	"/model":   "switch between Butter, Caramel and Maple",
	"/compact": "summarize the session to free context",
	"/tree":    "go back to an earlier message; the old branch stays",
	"/fork":    "copy the session up to a message into a new one",
	"/rewind":  "undo the last turn's file changes",
	"/resume":  "open an earlier session in this directory",
	"/new":     "start a fresh session",
	"/trust":   "show this repo's trust list",
	"/help":    "keys and commands",
	"/exit":    "quit",
}

func (m *model) historyPath() string { return filepath.Join(m.opt.DataDir, "history.jsonl") }

func (m *model) loadHistory() {
	f, err := os.Open(m.historyPath())
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for sc.Scan() {
		var s string
		if json.Unmarshal(sc.Bytes(), &s) == nil && s != "" {
			m.history = append(m.history, s)
		}
	}
	if len(m.history) > 1000 {
		m.history = m.history[len(m.history)-1000:]
	}
	m.histIdx = len(m.history)
}

func (m *model) addHistory(s string) {
	if s == "" || (len(m.history) > 0 && m.history[len(m.history)-1] == s) {
		m.histIdx = len(m.history)
		return
	}
	m.history = append(m.history, s)
	m.histIdx = len(m.history)
	_ = os.MkdirAll(m.opt.DataDir, 0o755)
	f, err := os.OpenFile(m.historyPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(s)
	_, _ = f.Write(append(b, '\n'))
}

func (m *model) historyMove(delta int) bool {
	if len(m.history) == 0 {
		return false
	}
	if delta < 0 && m.input.Line() > 0 {
		return false
	}
	if delta > 0 && m.input.Line() < m.input.LineCount()-1 {
		return false
	}
	if m.histIdx == len(m.history) {
		m.draft = m.input.Value()
	}
	next := m.histIdx + delta
	if next < 0 || next > len(m.history) {
		return true
	}
	m.histIdx = next
	if next == len(m.history) {
		m.input.SetValue(m.draft)
	} else {
		m.input.SetValue(m.history[next])
	}
	m.input.MoveToEnd()
	return true
}

func (m *model) searchHit() string {
	if m.searchQ == "" {
		return ""
	}
	q := strings.ToLower(m.searchQ)
	skip := m.searchSkip
	for i := len(m.history) - 1; i >= 0; i-- {
		if strings.Contains(strings.ToLower(m.history[i]), q) {
			if skip == 0 {
				return m.history[i]
			}
			skip--
		}
	}
	return ""
}

func (m *model) onSearchKey(k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "esc", "ctrl+c":
		m.searching = false
	case "enter", "tab":
		if hit := m.searchHit(); hit != "" {
			m.input.SetValue(hit)
			m.input.MoveToEnd()
		}
		m.searching = false
	case "ctrl+r":
		m.searchSkip++
		if m.searchHit() == "" {
			m.searchSkip--
		}
	case "backspace":
		if r := []rune(m.searchQ); len(r) > 0 {
			m.searchQ = string(r[:len(r)-1])
			m.searchSkip = 0
		}
	default:
		if t := k.Key().Text; t != "" {
			m.searchQ += t
			m.searchSkip = 0
		}
	}
	return nil
}

func (m *model) onPaste(content string) {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Count(content, "\n") + 1
	if lines < 12 && len(content) < 2000 {
		m.input.InsertString(content)
		return
	}
	m.pasteN++
	tag := fmt.Sprintf("[pasted %d lines #%d]", lines, m.pasteN)
	if m.pastes == nil {
		m.pastes = map[string]string{}
	}
	m.pastes[tag] = content
	m.input.InsertString(tag)
}

func (m *model) expandPastes(s string) string {
	for tag, content := range m.pastes {
		s = strings.ReplaceAll(s, tag, content)
	}
	return s
}

func lastWord(s string) string {
	i := strings.LastIndexAny(s, " \n\t")
	return s[i+1:]
}

func (m *model) updateMenu() {
	v := m.input.Value()
	m.menu = nil
	if v == "" || strings.HasSuffix(v, " ") || strings.HasSuffix(v, "\n") {
		return
	}
	var items []menuItem
	word := lastWord(v)
	switch {
	case strings.HasPrefix(v, "/") && !strings.ContainsAny(v, " \n"):
		for _, c := range client.Commands {
			if strings.HasPrefix(c, v) {
				items = append(items, menuItem{label: c, insert: c, hint: commandHints[c]})
			}
		}
	case strings.HasPrefix(word, "@") && strings.TrimSpace(v) == word:
		q := strings.ToLower(word[1:])
		for _, a := range m.eng.Agents() {
			if strings.HasPrefix(strings.ToLower(a.Name), q) {
				items = append(items, menuItem{label: "@" + a.Name, insert: "@" + a.Name, hint: a.Description})
			}
		}
	case strings.HasPrefix(word, "&"):
		for _, f := range m.matchFiles(word[1:]) {
			items = append(items, menuItem{label: "&" + f, insert: "&" + f})
		}
	}
	if len(items) == 0 || (len(items) == 1 && items[0].insert == word) {
		return
	}
	m.menu = &menu{items: items, word: word}
}

func (m *model) acceptMenu() {
	if m.menu == nil || len(m.menu.items) == 0 {
		return
	}
	it := m.menu.items[m.menu.sel]
	v := m.input.Value()
	m.input.SetValue(v[:len(v)-len(m.menu.word)] + it.insert + " ")
	m.input.MoveToEnd()
	m.menu = nil
}

func (m *model) matchFiles(q string) []string {
	if m.files == nil {
		root := m.eng.Repo().Root
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			name := d.Name()
			if d.IsDir() && p != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" || name == "dist" || name == "build") {
				return filepath.SkipDir
			}
			if !d.IsDir() {
				rel, _ := filepath.Rel(m.opt.Cwd, p)
				m.files = append(m.files, rel)
			}
			if len(m.files) > 20000 {
				return filepath.SkipAll
			}
			return nil
		})
		if m.files == nil {
			m.files = []string{}
		}
	}
	q = strings.ToLower(q)
	type scored struct {
		path  string
		score int
	}
	var hits []scored
	for _, f := range m.files {
		lf := strings.ToLower(f)
		i := strings.Index(lf, q)
		if i < 0 {
			continue
		}
		s := i + len(f)
		if strings.HasPrefix(strings.ToLower(filepath.Base(f)), q) {
			s -= 1000
		}
		hits = append(hits, scored{f, s})
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].score < hits[j].score })
	var out []string
	for i := 0; i < len(hits) && i < 6; i++ {
		out = append(out, hits[i].path)
	}
	return out
}

func (m *model) onMenuKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.menu == nil {
		return nil, false
	}
	switch k.String() {
	case "up", "ctrl+p":
		m.menu.sel = (m.menu.sel - 1 + len(m.menu.items)) % len(m.menu.items)
		return nil, true
	case "down", "ctrl+n":
		m.menu.sel = (m.menu.sel + 1) % len(m.menu.items)
		return nil, true
	case "tab":
		m.acceptMenu()
		return nil, true
	case "enter":
		it := m.menu.items[m.menu.sel]
		if strings.HasPrefix(it.insert, "/") {
			m.input.SetValue(it.insert)
			m.menu = nil
			return nil, false
		}
		m.acceptMenu()
		return nil, true
	case "esc":
		m.menu = nil
		return nil, true
	}
	return nil, false
}

func (m *model) onPickerKey(k tea.KeyPressMsg) tea.Cmd {
	p := m.picker
	switch k.String() {
	case "up", "ctrl+p":
		p.sel = (p.sel - 1 + len(p.items)) % len(p.items)
	case "down", "ctrl+n":
		p.sel = (p.sel + 1) % len(p.items)
	case "esc", "ctrl+c":
		m.picker = nil
	case "enter":
		m.picker = nil
		return p.onPick(p.items[p.sel])
	}
	return nil
}

func (m *model) renderMenu() string {
	var lines []string
	w := 0
	for _, it := range m.menu.items {
		w = max(w, len([]rune(it.label)))
	}
	for i, it := range m.menu.items {
		label := it.label + strings.Repeat(" ", w-len([]rune(it.label)))
		hint := clip(it.hint, max(0, m.width-w-8))
		if i == m.menu.sel {
			lines = append(lines, "  "+m.th.bold.Render(label)+"  "+m.th.dim.Render(hint))
		} else {
			lines = append(lines, "  "+m.th.dim.Render(label)+"  "+m.th.faint.Render(hint))
		}
	}
	return strings.Join(lines, "\n")
}

func (m *model) renderPicker() string {
	p := m.picker
	lines := []string{m.th.bold.Render(p.title) + m.th.faint.Render("  ↑↓ enter · esc")}
	visible := max(3, min(len(p.items), m.height-8))
	start := 0
	if p.sel >= visible {
		start = p.sel - visible + 1
	}
	for i := start; i < len(p.items) && i < start+visible; i++ {
		it := p.items[i]
		mark := "  "
		if it.current {
			mark = "• "
		}
		label := clip(it.label, max(10, m.width-len([]rune(it.hint))-8))
		if i == p.sel {
			lines = append(lines, "❯ "+mark+m.th.bold.Render(label)+"  "+m.th.dim.Render(it.hint))
		} else {
			lines = append(lines, "  "+mark+m.th.dim.Render(label)+"  "+m.th.faint.Render(it.hint))
		}
	}
	return strings.Join(lines, "\n")
}

func (m *model) pickTier() {
	cur := m.tierName()
	var items []pickItem
	for _, t := range []string{"butter", "caramel", "maple"} {
		items = append(items, pickItem{label: titleCase(t), value: t, current: t == cur, hint: tierHints[t]})
	}
	m.picker = &picker{title: "Model", items: items, onPick: func(it pickItem) tea.Cmd {
		if err := m.eng.SetTier(context.Background(), it.value); err != nil {
			m.print(m.th.faint.Render("· " + err.Error()))
			return nil
		}
		m.print(m.th.faint.Render("· now on " + titleCase(it.value)))
		return nil
	}}
	for i, it := range items {
		if it.current {
			m.picker.sel = i
		}
	}
}

var tierHints = map[string]string{"butter": "fast, cheap", "caramel": "balanced", "maple": "strongest"}

func (m *model) pickTree(fork bool) {
	if m.working {
		m.print(m.th.faint.Render("· waffle is working; press esc first"))
		return
	}
	var items []pickItem
	for _, n := range m.eng.Session().UserTree() {
		if fork && !n.OnPath {
			continue
		}
		items = append(items, pickItem{label: strings.Repeat("  ", n.Depth) + n.Text, value: n.Entry.ID, current: n.OnPath, hint: n.Entry.Time.Local().Format("15:04")})
	}
	if len(items) == 0 {
		m.print(m.th.faint.Render("· no messages yet"))
		return
	}
	title := "Go back to before a message"
	if fork {
		title = "Fork the session before a message"
	}
	m.picker = &picker{title: title, items: items, sel: len(items) - 1, onPick: func(it pickItem) tea.Cmd {
		if fork {
			s, text, err := m.eng.Fork(it.value)
			if err != nil {
				m.print(m.th.faint.Render("· " + err.Error()))
				return nil
			}
			m.next = []string{"-r", s.ID, "-prefill", text}
			return tea.Quit
		}
		text, err := m.eng.Branch(it.value)
		if err != nil {
			m.print(m.th.faint.Render("· " + err.Error()))
			return nil
		}
		m.print(m.th.faint.Render("· branched before: " + clip(text, m.width-22)))
		m.input.SetValue(text)
		m.input.MoveToEnd()
		return nil
	}}
}

func (m *model) pickSession() {
	list, err := session.List(m.opt.DataDir, m.opt.Cwd)
	if err != nil || len(list) == 0 {
		m.print(m.th.faint.Render("· no earlier sessions here"))
		return
	}
	var items []pickItem
	for _, s := range list {
		if len(items) == 30 {
			break
		}
		title := s.Title
		if title == "" {
			title = "(empty)"
		}
		items = append(items, pickItem{label: title, value: s.ID, current: s.ID == m.eng.Session().ID, hint: s.Time.Local().Format("Jan 2 15:04")})
	}
	m.picker = &picker{title: "Resume a session", items: items, onPick: func(it pickItem) tea.Cmd {
		if it.value == m.eng.Session().ID {
			return nil
		}
		m.next = []string{"-r", it.value}
		return tea.Quit
	}}
}
