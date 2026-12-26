package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/michelangelogubinelli/waffle/internal/agent"
	"github.com/michelangelogubinelli/waffle/internal/client"
)

func (m *model) noteBlock(s string) block {
	return func(w int) string { return m.note(s, w) }
}

func (m *model) errorBlock(s string) block {
	return func(w int) string { return wrapped(m.th.bad, s, w) }
}

func (m *model) userBlock(text string) block {
	return func(w int) string {
		return m.shaded(strings.Split(paint(m.th.box(), wrapPlain(text, max(20, w)-gutterWidth-2)), "\n"), w)
	}
}

func (m *model) replyBlock(text string, first bool) block {
	return func(w int) string {
		body := m.md.render(text, max(20, w-gutterWidth-2), m.th.dark)
		if first {
			return entry(markItem, body)
		}
		return continued(body)
	}
}

func (m *model) thoughtBlock(text string, limit int) block {
	return func(w int) string {
		lines := thoughtLines(text, w-len(margin)-2)
		more := 0
		if limit > 0 && len(lines) > limit {
			lines, more = lines[:limit], len(lines)-limit
		}
		s := paint(m.th.faint.Italic(true), lines)
		if more > 0 {
			s += "\n" + m.more(more)
		}
		return indent(s, margin, margin)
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

func (m *model) outputBlock(head, out string) block {
	return func(w int) string {
		body, more := collapse(out, 8)
		var lines []string
		for _, l := range strings.Split(body, "\n") {
			lines = append(lines, m.th.dim.Render(clip(l, w-detailWidth)))
		}
		if more > 0 {
			lines = append(lines, m.more(more))
		}
		s := detail(strings.Join(lines, "\n"))
		if head != "" {
			s = head + "\n" + s
		}
		return s
	}
}

func (m *model) agentLead(mark string, w int, lead, title, tail string) string {
	room := max(10, w-lipgloss.Width(stripANSI(lead))-lipgloss.Width(stripANSI(tail))-8)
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
		return head + "\n" + detail(m.th.faint.Render("working in the background"))
	}
}

func (m *model) agentDoneBlock(a *liveAgent, took time.Duration, ok bool) block {
	steps := a.steps
	return func(w int) string {
		mark, word := m.th.ok.Render(markItem), " is back"
		if !ok {
			mark, word = m.th.fail.Render(markItem), " stopped"
		}
		head := m.agentLead(mark, w, m.th.bold.Render(agent.DisplayName(a.name))+word, a.title, "")
		info := m.th.soft.Render("took "+elapsed(took)+" · "+plural(steps, "step")) + m.th.faint.Render(" · ctrl+o to read")
		return head + "\n" + detail(info)
	}
}

func (m *model) agentAnswerBlock(a *liveAgent, text string) block {
	return func(w int) string {
		body := m.md.render(strings.TrimSpace(text), max(20, w-detailWidth), m.th.dark)
		return m.agentLead(markItem, w, m.th.bold.Render(agent.DisplayName(a.name)), a.title, "") + "\n" + detail(body)
	}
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
	"todo": "Todo", "memory": "Memory",
}

func (m *model) callText(call *client.Call) string {
	return m.toolTitle(call.Name) + "(" + client.Summary(call.Name, call.Args) + ")"
}

func (m *model) toolTitle(name string) string {
	if t, ok := toolTitles[name]; ok {
		return t
	}
	if t, ok := m.titles[name]; ok {
		return t
	}
	for _, t := range m.eng.Tools() {
		if s, ok := t.(interface{ Source() string }); ok && t.Name() == name {
			m.titles[name] = s.Source() + " · " + strings.TrimPrefix(name, s.Source()+"_")
			return m.titles[name]
		}
	}
	return name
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
	args := clip(client.Summary(call.Name, call.Args), max(2, w-lipgloss.Width(title+tail)-8))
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
	"judge": "  · judged", "judge+": "  · judged", "trust": "  · trusted",
	"you": "  · allowed by you", "you, always": "  · allowed by you",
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
		if strings.TrimSpace(stripANSI(body)) == "" {
			return head
		}
		return head + "\n" + detail(body)
	}
}

func (m *model) memoryBlock(call *client.Call, res *client.Result) block {
	var in struct{ Action, Text string }
	_ = json.Unmarshal(call.Args, &in)
	word := "Remembered"
	if in.Action == "forget" {
		word = "Forgot"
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
		return m.th.dim.Render(fmt.Sprintf("%d added, %d removed", adds, dels)) + "\n" + m.diff(res.Diff, w, 24)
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

func (m *model) diffBlock(diff string) block {
	return func(w int) string { return detail(m.diff(diff, w, 0)) }
}

func (m *model) diff(diff string, w, limit int) string {
	body, more := collapse(diff, limit)
	w = max(20, w-detailWidth)
	var out []string
	for _, l := range strings.Split(body, "\n") {
		if l == "" {
			continue
		}
		kind := l[0]
		num, text, _ := strings.Cut(l[1:], "\t")
		text = strings.ReplaceAll(text, "\t", "    ")
		row := clip(fmt.Sprintf("%4s %c %s", num, kind, text), w)
		p := len(fmt.Sprintf("%4s ", num))
		switch {
		case kind == '+' && len(row) > p:
			pad := strings.Repeat(" ", max(0, w-lipgloss.Width(row)))
			out = append(out, m.th.add.Render(row[:p])+m.th.addSign.Render(row[p:p+1])+m.th.add.Render(row[p+1:]+pad))
		case kind == '-' && len(row) > p:
			out = append(out, m.th.del.Render(row[:p])+m.th.delSign.Render(row[p:p+1])+m.th.del.Render(row[p+1:]))
		default:
			out = append(out, m.th.faint.Render(row))
		}
	}
	if more > 0 {
		out = append(out, m.more(more))
	}
	return strings.Join(out, "\n")
}

func (m *model) blockedBlock(call *client.Call, reason string, hook bool) block {
	return func(w int) string {
		if hook {
			head := m.callLine(call, blocked, w, "  · blocked by a hook")
			return head + "\n" + detail(paint(m.th.dim, wrapPlain(reason, w-detailWidth-1)))
		}
		head := m.callLine(call, blocked, w, "  · blocked")
		body := paint(m.th.dim, wrapPlain("Blocked: "+reason, w-detailWidth-1))
		keys := m.th.faint.Render("ctrl+y allow once · ctrl+t always for this repo")
		return head + "\n" + detail(body+"\n"+keys)
	}
}

func (m *model) fileBlock(path, content string) block {
	return func(w int) string {
		return continued(m.th.dim.Render(path) + "\n" + paint(m.th.faint, wrapPlain(content, w-gutterWidth-2)))
	}
}
