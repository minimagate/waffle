package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/config"
	wm "github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/session"
	"github.com/minimagate/waffle/internal/tool"
)

type noteMsg string

type compactedMsg struct{ err error }

type bangMsg struct {
	out string
	err error
}

const busy = "Waffle is working; press esc first"

var tierHints = map[string]string{"butter": "fast, cheap", "caramel": "balanced", "maple": "strongest"}

func (m *model) command(in client.Input) tea.Cmd {
	note := func(s string) { m.print(m.noteBlock(s)) }
	switch in.Command {
	case "/exit":
		return tea.Quit
	case "/help":
		lines := []string{
			"enter send · shift+enter or ctrl+j newline · ↑↓ history · ctrl+r search",
			"while working: enter steers this turn · alt+enter queues the next · esc stops and returns unsent messages",
			"shift+tab auto or plan · ctrl+o expand the last item · ctrl+y allow a blocked call once · ctrl+t always here",
			"!cmd run it yourself · &file attach · @agent send an agent · ctrl+c clear, stop, twice to quit",
			strings.Join(builtinNames(), " "),
		}
		var mine []string
		for _, c := range m.eng.Commands() {
			mine = append(mine, "/"+c.Name)
		}
		if len(mine) > 0 {
			lines = append(lines, "yours: "+strings.Join(mine, " "))
		}
		note(strings.Join(lines, "\n"))
	case "/model":
		if in.Arg == "" {
			m.pickTier()
			return nil
		}
		return m.setTier(in.Arg)
	case "/compact":
		if m.busy() {
			note(busy)
			return nil
		}
		ctx, cancel := context.WithCancel(context.Background())
		m.compactCancel = cancel
		m.live.compacting, m.live.at, m.live.base = true, time.Now(), m.eng.Usage()
		eng := m.eng
		return func() tea.Msg { return compactedMsg{eng.Compact(ctx)} }
	case "/rewind":
		if m.busy() {
			note(busy)
			return nil
		}
		r, err := m.eng.Rewind()
		if err != nil {
			note(err.Error())
			return nil
		}
		files := "no files changed"
		switch n := len(r.Restored); {
		case n == 1:
			files = "restored 1 file"
		case n > 1:
			files = fmt.Sprintf("restored %d files", n)
		}
		note(fmt.Sprintf("rewound before %q · %s", clip(r.Text, 50), files))
		m.input.SetValue(r.Text)
		m.input.MoveToEnd()
	case "/tree":
		m.pickTree(false)
	case "/fork":
		m.pickTree(true)
	case "/resume":
		if m.busy() {
			note(busy)
			return nil
		}
		m.pickSession()
	case "/new":
		if m.busy() {
			note(busy)
			return nil
		}
		m.next = []string{}
		return tea.Quit
	case "/waffle":
		if m.busy() {
			note(busy)
			return nil
		}
		in, made, err := m.eng.SetUpRepo()
		if err != nil {
			note("setup: " + err.Error())
			return nil
		}
		if len(made) > 0 {
			note("created " + strings.Join(made, ", "))
		}
		m.recordSent(in.Text, "/waffle")
		m.eng.Submit(in)
	case "/copy":
		text := lastReply(m.eng.Session().Messages())
		if text == "" {
			note("nothing to copy yet")
			return nil
		}
		note(fmt.Sprintf("copied the last reply · %d lines", strings.Count(text, "\n")+1))
		return tea.SetClipboard(text)
	case "/memory":
		mem := m.eng.Memory()
		user, project, journal := sanitizeAll(mem.Notes("user")), sanitizeAll(mem.Notes("project")), mem.Journal()
		for i := range journal {
			journal[i].Text = sanitize(journal[i].Text, true)
		}
		if len(user)+len(project)+len(journal) == 0 {
			note("Waffle remembers nothing yet · it reflects on each session when it ends")
			return nil
		}
		m.print(m.memoryPage(memoryView{
			project: m.eng.Repo().Name, user: user, notes: project,
			journal: journal[max(0, len(journal)-3):], sessions: len(journal), dir: shortHome(mem.Dir()),
		}))
	case "/jobs":
		jobs := m.eng.Jobs()
		if len(jobs) == 0 {
			note("no jobs in this session · agents and background commands show here")
			return nil
		}
		var lines []string
		for _, j := range jobs {
			lines = append(lines, sanitize(j.Line(), true))
		}
		m.print(m.fileBlock("jobs", strings.Join(lines, "\n")))
	case "/stop":
		stopped, err := m.eng.StopJob(strings.TrimSpace(in.Arg))
		switch {
		case err != nil:
			note(err.Error())
		case len(stopped) == 0:
			note("nothing is running")
		default:
			var ids []string
			for _, j := range stopped {
				ids = append(ids, j.ID)
			}
			note("stopped " + strings.Join(ids, ", "))
		}
	case "/tools":
		m.print(m.fileBlock("tools", m.toolsText()))
	case "/trust":
		b, err := os.ReadFile(m.eng.TrustPath())
		if err != nil {
			note("nothing trusted in this repo yet · ctrl+t on a blocked call adds it")
			return nil
		}
		m.print(m.fileBlock(shortHome(m.eng.TrustPath()), strings.TrimSpace(string(b))))
	}
	return nil
}

func (m *model) bang(text string) tea.Cmd {
	m.print(m.userBlock("!" + text))
	eng := m.eng
	return func() tea.Msg {
		out, err := eng.Bang(context.Background(), text)
		return bangMsg{out: sanitize(out, true), err: err}
	}
}

func (m *model) setTier(name string) tea.Cmd {
	name = strings.ToLower(name)
	eng := m.eng
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := eng.SetTier(ctx, name); err != nil {
			return noteMsg(err.Error())
		}
		return noteMsg("now on " + tierLabel(eng.Model()))
	}
}

func (m *model) pickTier() {
	cur := m.eng.Model().Tier
	var items []pickItem
	for _, t := range wm.TierOrder {
		items = append(items, pickItem{label: tierLabel(&wm.Model{Tier: t}), value: t, current: t == cur, hint: tierHints[t]})
	}
	m.picker = &picker{title: "Model", items: items, onPick: func(it pickItem) tea.Cmd {
		return m.setTier(it.value)
	}}
	m.picker.selectCurrent()
}

func (m *model) pickTree(fork bool) {
	if m.busy() {
		m.print(m.noteBlock(busy))
		return
	}
	var items []pickItem
	for _, n := range m.eng.Session().UserTree() {
		if fork && !n.OnPath {
			continue
		}
		items = append(items, pickItem{label: sanitize(strings.Repeat("  ", n.Depth)+n.Text, true), value: n.Entry.ID, current: n.OnPath, hint: n.Entry.Time.Local().Format("15:04")})
	}
	if len(items) == 0 {
		m.print(m.noteBlock("no messages yet"))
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
				m.print(m.noteBlock(err.Error()))
				return nil
			}
			m.next = []string{"-r", s.ID, "-prefill", text}
			return tea.Quit
		}
		text, err := m.eng.Branch(it.value)
		if err != nil {
			m.print(m.noteBlock(err.Error()))
			return nil
		}
		m.print(m.noteBlock("branched before: " + text))
		m.input.SetValue(text)
		m.input.MoveToEnd()
		return nil
	}}
}

func (m *model) pickSession() {
	list, err := session.List(m.opt.DataDir, m.opt.Cwd)
	if err != nil || len(list) == 0 {
		m.print(m.noteBlock("no earlier sessions here"))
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
		items = append(items, pickItem{label: sanitize(title, true), value: s.ID, current: s.ID == m.eng.Session().ID, hint: s.Time.Local().Format("Jan 2 15:04")})
	}
	m.picker = &picker{title: "Resume a session", items: items, onPick: func(it pickItem) tea.Cmd {
		if it.value == m.eng.Session().ID {
			return nil
		}
		m.next = []string{"-r", it.value}
		return tea.Quit
	}}
}

func builtinNames() []string {
	var out []string
	for _, c := range client.Commands {
		out = append(out, c.Name)
	}
	return out
}

func lastReply(msgs []wm.Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == wm.Assistant {
			if t := strings.TrimSpace(msgs[i].Text()); t != "" {
				return t
			}
		}
	}
	return ""
}

func (m *model) toolsText() string {
	var builtin []string
	bySource := map[string][]string{}
	for _, t := range m.eng.Tools() {
		if src := tool.Source(t); src != "" {
			bySource[src] = append(bySource[src], t.Name())
			continue
		}
		builtin = append(builtin, t.Name())
	}
	lines := []string{"built in: " + strings.Join(builtin, ", ")}
	servers, ready := m.eng.Servers()
	if !ready {
		lines = append(lines, "MCP servers are still connecting")
	}
	for _, st := range servers {
		switch {
		case st.Err != nil:
			lines = append(lines, st.Name+": failed · "+st.Err.Error())
		case len(bySource[st.Name]) == 0 && len(st.Tools) > 0:
			lines = append(lines, fmt.Sprintf("%s: %d tools, loaded with the first message", st.Name, len(st.Tools)))
		default:
			lines = append(lines, st.Name+": "+strings.Join(bySource[st.Name], ", "))
		}
	}
	if len(servers) == 0 && ready {
		lines = append(lines, "no MCP servers · add them under [mcp.<name>] in "+shortHome(config.GlobalPath()))
	}
	return strings.Join(lines, "\n")
}
