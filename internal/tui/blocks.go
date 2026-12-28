package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/minimagate/waffle/internal/agent"
	"github.com/minimagate/waffle/internal/client"
	"github.com/minimagate/waffle/internal/tool"
)

func (m *model) noteBlock(s string) block {
	return func(w int) string { return m.note(s, w) }
}

func (m *model) errorBlock(s string) block {
	return func(w int) string { return wrapped(m.th.bad, s, w) }
}

func (m *model) userBlock(text string) block {
	return func(w int) string {
		return m.shaded(m.tint(wrapPlain(text, max(20, w)-gutterWidth-1), text), w)
	}
}

func (m *model) replyBlock(text string, first bool) block {
	return func(w int) string {
		body := m.md.render(text, max(20, w-gutterWidth-1), m.th.dark)
		if first {
			return entry(m.th.dim.Render(markReply), body)
		}
		return continued(body)
	}
}

func (m *model) thoughtBlock(text string, limit int) block {
	return func(w int) string {
		lines := thoughtLines(text, w-len(margin)-1)
		more := 0
		if limit > 0 && len(lines) > limit {
			lines, more = lines[:limit], len(lines)-limit
		}
		s := paint(m.th.faint.Italic(true), lines)
		if more > 0 {
			s += "\n" + m.more(more)
		}
		return s
	}
}

func thoughtLines(text string, w int) []string {
	var out []string
	for _, l := range wrapPlain(strings.TrimSpace(text), w) {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

func (m *model) fullBlock(text string) block {
	return func(w int) string { return wrapped(m.th.faint, text, w) }
}

func (m *model) doneBlock(took time.Duration, cancelled bool) block {
	at := time.Now().Format("3:04 PM")
	return func(int) string {
		if cancelled {
			return margin + m.th.soft.Render(markTurn+" Interrupted after "+elapsed(took))
		}
		return margin + m.th.soft.Render(markTurn+" Worked for "+elapsed(took)) + m.th.faint.Render(" · ") + m.th.soft.Render("done "+at)
	}
}

func (m *model) outputBlock(out string) block {
	return func(w int) string {
		body, more := collapse(out, 8)
		var lines []string
		for _, l := range strings.Split(body, "\n") {
			lines = append(lines, m.th.dim.Render(clip(l, w-detailWidth)))
		}
		if more > 0 {
			lines = append(lines, m.more(more))
		}
		return detail(strings.Join(lines, "\n"))
	}
}

func (m *model) agentLead(mark string, w int, lead, title, tail string) string {
	room := max(10, w-lipgloss.Width(lead)-lipgloss.Width(tail)-8)
	line := margin + mark + " " + lead
	if title != "" {
		line += m.th.faint.Render(" · ") + m.th.dim.Render(clip(title, room))
	}
	return line + tail
}

func (m *model) sentBlock(a *liveAgent) block {
	return func(w int) string {
		head := margin + m.th.soft.Render(markItem) + " " + "Sent " + m.th.bold.Render(agent.DisplayName(a.name))
		if a.title != "" {
			head += " to " + clip(lowerFirst(a.title), max(10, w-len(a.name)-16))
		} else {
			head += " off"
		}
		return head + "\n" + detail(m.th.faint.Render("Working in the background"))
	}
}

func (m *model) agentDoneBlock(a *liveAgent, took time.Duration, ok, hasText bool) block {
	steps := a.steps
	return func(w int) string {
		mark, word := m.th.ok.Render(markItem), " is back"
		if !ok {
			mark, word = m.th.fail.Render(markItem), " stopped"
		}
		head := m.agentLead(mark, w, m.th.bold.Render(agent.DisplayName(a.name))+word, a.title, "")
		info := m.th.soft.Render("Took " + elapsed(took) + " · " + plural(steps, "step"))
		if hasText {
			info += m.th.faint.Render(" · ctrl+o to read")
		}
		return head + "\n" + detail(info)
	}
}

func (m *model) agentAnswerBlock(a *liveAgent, text string) block {
	return func(w int) string {
		body := m.md.render(strings.TrimSpace(text), max(20, w-detailWidth), m.th.dark)
		return m.agentLead(m.th.soft.Render(markItem), w, m.th.bold.Render(agent.DisplayName(a.name)), a.title, "") + "\n" + detail(body)
	}
}

func upperFirst(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

func lowerFirst(s string) string {
	r := []rune(s)
	if len(r) > 1 && unicode.IsUpper(r[0]) && !unicode.IsUpper(r[1]) {
		r[0] = unicode.ToLower(r[0])
	}
	return string(r)
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

var toolTitles = map[string]string{
	"read": "Read", "glob": "Find", "grep": "Search", "write": "Write", "edit": "Edit", "bash": "Run",
	"skill_list": "Skills", "skill_load": "Skill", "web_search": "Web search", "web_fetch": "Fetch", "agent": "Agent",
	"todo": "Todo", "memory": "Memory", "recall": "Recall", "jobs": "Jobs", "sessions": "Sessions", "worktree": "Worktree",
	"mcp_tools": "MCP tools", "mcp_call": "MCP call",
}

func (m *model) callText(call *client.Call) string {
	return m.toolTitle(call.Name) + "(" + sanitize(client.Summary(call.Name, call.Args), true) + ")"
}

func (m *model) toolTitle(name string) string {
	if t, ok := toolTitles[name]; ok {
		return t
	}
	if t, ok := m.titles[name]; ok {
		return t
	}
	for _, t := range m.eng.Tools() {
		if src := tool.Source(t); src != "" && t.Name() == name {
			m.titles[name] = upperFirst(src) + " · " + strings.TrimPrefix(name, src+"_")
			return m.titles[name]
		}
	}
	return upperFirst(name)
}

type callState int

const (
	running callState = iota
	succeeded
	failed
	blocked
)

func (m *model) status(st callState) lipgloss.Style {
	switch st {
	case succeeded:
		return m.th.ok
	case failed:
		return m.th.fail
	case blocked:
		return m.th.warn
	}
	return m.th.soft
}

func (m *model) callLine(call *client.Call, st callState, w int, tail string) string {
	title := m.toolTitle(call.Name)
	args := clip(sanitize(client.Summary(call.Name, call.Args), true), max(2, w-lipgloss.Width(title+tail)-8))
	name := m.th.bold
	if st == running {
		name = m.th.dim
	}
	line := margin + m.status(st).Render(markItem) + " " + name.Render(title) + m.th.dim.Render("("+args+")")
	if tail != "" {
		style := m.th.faint
		if st == failed || st == blocked {
			style = m.status(st)
		}
		line += style.Render(tail)
	}
	return line
}

var approvals = map[string]string{
	"trust": "  · trusted",
	"you":   "  · allowed by you", "you, always": "  · allowed by you",
}

func (m *model) toolBlock(call *client.Call, res *client.Result) block {
	if call.Name == "memory" && !res.IsError {
		return m.memoryBlock(call, res)
	}
	tail, st := approvals[res.By], succeeded
	if res.IsError {
		tail, st = tail+"  · failed", failed
	}
	return func(w int) string {
		head := m.callLine(call, st, w, tail)
		body := m.toolBody(call, res, w)
		if strings.TrimSpace(ansi.Strip(body)) == "" {
			return head
		}
		if res.Diff != "" {
			return head + "\n" + detail(body) + "\n" + m.diff(res.Diff, argPath(call.Args), w, 24)
		}
		return head + "\n" + detail(body)
	}
}

func (m *model) memoryBlock(call *client.Call, res *client.Result) block {
	var in struct{ Action, Text string }
	_ = json.Unmarshal(call.Args, &in)
	word := map[string]string{"forget": "Forgot", "update": "Updated"}[in.Action]
	if word == "" {
		word = "Remembered"
	}
	return func(w int) string {
		line := margin + m.th.ok.Render(markItem) + " " + m.th.bold.Render(word) + m.th.faint.Render(" · ") + m.th.dim.Render(clip(oneLine(in.Text), w-len(word)-8))
		if strings.HasPrefix(res.Content, "No ") {
			line += "\n" + detail(m.th.dim.Render(firstLine(res.Content)))
		}
		return line
	}
}

func (m *model) todoList(args json.RawMessage, w int) string {
	var in struct {
		Items []struct{ Text, Status string } `json:"items"`
	}
	_ = json.Unmarshal(args, &in)
	var lines []string
	for _, it := range in.Items {
		text := clip(oneLine(it.Text), w-detailWidth-3)
		switch it.Status {
		case "done":
			lines = append(lines, m.th.faint.Render("☒ ")+m.th.faint.Strikethrough(true).Render(text))
		case "active":
			lines = append(lines, m.th.bold.Render("☐ "+text))
		default:
			lines = append(lines, m.th.dim.Render("☐ "+text))
		}
	}
	return strings.Join(lines, "\n")
}

var countedTools = map[string]string{"read": "line", "skill_load": "line", "grep": "line", "skill_list": "line", "glob": "file"}

func (m *model) toolBody(call *client.Call, res *client.Result, w int) string {
	if res.Diff != "" {
		adds, dels := 0, 0
		for _, l := range strings.Split(res.Diff, "\n") {
			if strings.HasPrefix(l, "+") {
				adds++
			} else if strings.HasPrefix(l, "-") {
				dels++
			}
		}
		return m.th.dim.Render(fmt.Sprintf("%d added, %d removed", adds, dels))
	}
	if call.Name == "todo" && !res.IsError {
		return m.todoList(call.Args, w)
	}
	if unit, ok := countedTools[call.Name]; ok && !res.IsError {
		if strings.HasPrefix(res.Content, "No ") {
			return m.th.dim.Render(firstLine(res.Content))
		}
		n := strings.Count(strings.TrimRight(res.Content, "\n"), "\n") + 1
		return m.th.dim.Render(plural(n, unit))
	}
	if call.Name == "bash" {
		out := strings.Trim(res.Content, "\n")
		if out == "" {
			return m.th.dim.Render("No output")
		}
		return m.th.dim.Render(plural(strings.Count(out, "\n")+1, "line")) + m.th.faint.Render(" (ctrl+o to expand)")
	}
	out, more := collapse(res.Content, 3)
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		lines = append(lines, m.th.dim.Render(clip(l, w-detailWidth)))
	}
	if more > 0 {
		lines = append(lines, m.more(more))
	}
	return strings.Join(lines, "\n")
}

func (m *model) diffBlock(diff, path string) block {
	return func(w int) string { return m.diff(diff, path, w, 0) }
}

func (m *model) blockedBlock(call *client.Call, reason string, hook, overridable bool) block {
	return func(w int) string {
		if hook {
			head := m.callLine(call, blocked, w, "  · blocked by a hook")
			return head + "\n" + detail(paint(m.th.dim, wrapPlain(reason, w-detailWidth-1)))
		}
		head := m.callLine(call, blocked, w, "  · blocked")
		body := paint(m.th.dim, wrapPlain("Blocked: "+reason, w-detailWidth-1))
		if !overridable {
			return head + "\n" + detail(body)
		}
		keys := m.th.faint.Render("ctrl+y allow once · ctrl+t always for this repo")
		return head + "\n" + detail(body+"\n"+keys)
	}
}

func (m *model) fileBlock(path, content string) block {
	return func(w int) string {
		return continued(m.th.dim.Render(sanitize(path, true)) + "\n" + paint(m.th.faint, wrapPlain(sanitize(content, true), w-gutterWidth-1)))
	}
}

func argPath(args json.RawMessage) string {
	var in struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(args, &in)
	return in.Path
}

func (m *model) commandWord(text string) string {
	word, _, _ := strings.Cut(strings.TrimSpace(text), " ")
	if !strings.HasPrefix(word, "/") || strings.Contains(word, "\n") {
		return ""
	}
	if client.IsCommand(word) {
		return word
	}
	for _, c := range m.eng.Commands() {
		if "/"+c.Name == word {
			return word
		}
	}
	return ""
}
