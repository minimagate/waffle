package tui

import (
	"context"
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/michelangelogubinelli/waffle/internal/client"
	"github.com/michelangelogubinelli/waffle/internal/config"
	wm "github.com/michelangelogubinelli/waffle/internal/model"
	"github.com/michelangelogubinelli/waffle/internal/session"
)

type noteMsg string

type bangMsg struct {
	out string
	err error
}

const busy = "Waffle is working; press esc first"

var tiers = []string{"butter", "caramel", "maple"}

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
			strings.Join(client.Commands, " "),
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
		m.setTier(in.Arg)
	case "/compact":
		if m.live.working {
			note(busy)
			return nil
		}
		eng := m.eng
		return func() tea.Msg {
			if err := eng.Compact(context.Background()); err != nil {
				return noteMsg("compaction: " + err.Error())
			}
			return nil
		}
	case "/rewind":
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
	case "/tree":
		m.pickTree(false)
	case "/fork":
		m.pickTree(true)
	case "/resume":
		m.pickSession()
	case "/new":
		if m.live.working {
			note(busy)
			return nil
		}
		m.next = []string{}
		return tea.Quit
	case "/waffle":
		if m.live.working {
			note(busy)
			return nil
		}
		in, made, err := m.eng.Setup()
		if err != nil {
			note("setup: " + err.Error())
			return nil
		}
		if len(made) > 0 {
			note("created " + strings.Join(made, ", "))
		}
		m.sent[strings.TrimSpace(in.Text)] = "/waffle"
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
		user, project, journal := mem.Notes("user"), mem.Notes("project"), mem.Journal()
		if len(user)+len(project)+len(journal) == 0 {
			note("Waffle remembers nothing yet · it reflects on each session when it ends")
			return nil
		}
		var lines []string
		if len(user) > 0 {
			lines = append(lines, "About you")
			for _, n := range user {
				lines = append(lines, "  "+n)
			}
		}
		if len(project) > 0 {
			lines = append(lines, "About "+m.eng.Repo().Name)
			for _, n := range project {
				lines = append(lines, "  "+n)
			}
		}
		if len(journal) > 0 {
			lines = append(lines, "Last sessions")
			for _, j := range journal[max(0, len(journal)-3):] {
				lines = append(lines, "  "+j.When+" · "+strings.ReplaceAll(j.Text, "\n", " "))
			}
		}
		m.print(m.fileBlock(shortHome(mem.Dir()), strings.Join(lines, "\n")))
	case "/tools":
		m.print(m.fileBlock("tools", m.toolsText()))
	case "/trust":
		b, err := os.ReadFile(m.eng.TrustPath())
		if err != nil {
			note("nothing trusted in this repo yet · ctrl+t on a blocked call adds it")
			return nil
		}
		m.print(m.fileBlock(shortHome(m.eng.TrustPath()), strings.TrimSpace(string(b))))
	default:
		note(in.Command + " is not available")
	}
	return nil
}

func (m *model) bang(text string) tea.Cmd {
	m.print(m.userBlock("!" + text))
	eng := m.eng
	return func() tea.Msg {
		out, err := eng.Bang(context.Background(), text)
		return bangMsg{out: out, err: err}
	}
}

func (m *model) setTier(name string) {
	if err := m.eng.SetTier(context.Background(), name); err != nil {
		m.print(m.noteBlock(err.Error()))
		return
	}
	m.print(m.noteBlock("now on " + m.tierName()))
}

func (m *model) pickTier() {
	cur := m.tierName()
	var items []pickItem
	for _, t := range tiers {
		items = append(items, pickItem{label: t, value: t, current: t == cur, hint: tierHints[t]})
	}
	m.picker = &picker{title: "Model", items: items, onPick: func(it pickItem) tea.Cmd {
		m.setTier(it.value)
		return nil
	}}
	m.picker.selectCurrent()
}

func (m *model) pickTree(fork bool) {
	if m.live.working {
		m.print(m.noteBlock(busy))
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
		if s, ok := t.(interface{ Source() string }); ok {
			bySource[s.Source()] = append(bySource[s.Source()], t.Name())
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
