package tui

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/michelangelogubinelli/waffle/internal/client"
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

func (mn *menu) move(d int) { mn.sel = (mn.sel + d + len(mn.items)) % len(mn.items) }

func (mn *menu) view(th theme, width int) string {
	w := 0
	for _, it := range mn.items {
		w = max(w, len([]rune(it.label)))
	}
	lines := make([]string, len(mn.items))
	for i, it := range mn.items {
		label := it.label + strings.Repeat(" ", w-len([]rune(it.label)))
		hint := clip(it.hint, max(0, width-w-8))
		if i == mn.sel {
			lines[i] = bodyIndent + th.bold.Render(label) + "  " + th.dim.Render(hint)
		} else {
			lines[i] = bodyIndent + th.dim.Render(label) + "  " + th.faint.Render(hint)
		}
	}
	return strings.Join(lines, "\n")
}

var commandHints = map[string]string{
	"/model":   "switch between butter, caramel and maple",
	"/compact": "summarize the session to free context",
	"/tree":    "go back to an earlier message; the old branch stays",
	"/fork":    "copy the session up to a message into a new one",
	"/rewind":  "undo the last turn's file changes",
	"/resume":  "open an earlier session in this directory",
	"/new":     "start a fresh session",
	"/waffle":  "set this repo up: .waffle/ and a WAFFLE.md written from the code",
	"/copy":    "copy the last reply to the clipboard",
	"/memory":  "what Waffle remembers about you and this repo",
	"/tools":   "every tool, with MCP servers and their state",
	"/trust":   "show this repo's trust list",
	"/help":    "keys and commands",
	"/exit":    "quit",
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
		for _, c := range m.eng.Commands() {
			if strings.HasPrefix("/"+c.Name, v) && commandHints["/"+c.Name] == "" {
				items = append(items, menuItem{label: "/" + c.Name, insert: "/" + c.Name, hint: c.Description})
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
		for _, f := range m.files.match(word[1:]) {
			items = append(items, menuItem{label: "&" + f, insert: "&" + f})
		}
	}
	if len(items) == 0 || (len(items) == 1 && items[0].insert == word) {
		return
	}
	m.menu = &menu{items: items, word: word}
}

func (m *model) acceptMenu() {
	it := m.menu.items[m.menu.sel]
	v := m.input.Value()
	if !strings.HasSuffix(v, m.menu.word) {
		m.menu = nil
		return
	}
	m.input.SetValue(v[:len(v)-len(m.menu.word)] + it.insert + " ")
	m.input.MoveToEnd()
	m.menu = nil
}

func (m *model) onMenuKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.menu == nil {
		return nil, false
	}
	switch k.String() {
	case "up", "ctrl+p":
		m.menu.move(-1)
	case "down", "ctrl+n":
		m.menu.move(1)
	case "tab":
		m.acceptMenu()
	case "enter":
		if it := m.menu.items[m.menu.sel]; strings.HasPrefix(it.insert, "/") {
			m.input.SetValue(it.insert)
			m.menu = nil
			return nil, false
		}
		m.acceptMenu()
	case "esc":
		m.menu = nil
	default:
		return nil, false
	}
	return nil, true
}

type pastes struct {
	byTag map[string]string
	n     int
}

func (p *pastes) add(content string) string {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Count(content, "\n") + 1
	if lines < 12 && len(content) < 2000 {
		return content
	}
	p.n++
	tag := fmt.Sprintf("[pasted %d lines #%d]", lines, p.n)
	if p.byTag == nil {
		p.byTag = map[string]string{}
	}
	p.byTag[tag] = content
	return tag
}

func (p *pastes) expand(s string) string {
	for tag, content := range p.byTag {
		s = strings.ReplaceAll(s, tag, content)
	}
	return s
}

type fileIndex struct {
	root, cwd string
	paths     []string
}

func (fi *fileIndex) match(q string) []string {
	if fi.paths == nil {
		fi.scan()
	}
	q = strings.ToLower(q)
	type scored struct {
		path  string
		score int
	}
	var hits []scored
	for _, f := range fi.paths {
		i := strings.Index(strings.ToLower(f), q)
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

var skippedDirs = map[string]bool{"node_modules": true, "vendor": true, "dist": true, "build": true}

func (fi *fileIndex) scan() {
	fi.paths = []string{}
	_ = filepath.WalkDir(fi.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() && p != fi.root && (strings.HasPrefix(name, ".") || skippedDirs[name]) {
			return filepath.SkipDir
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(fi.cwd, p)
			fi.paths = append(fi.paths, rel)
		}
		if len(fi.paths) > 20000 {
			return filepath.SkipAll
		}
		return nil
	})
}
