package client

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/model"
)

type Kind string

const (
	TurnStart      Kind = "turn.start"
	TextDelta      Kind = "text.delta"
	ReasoningDelta Kind = "reasoning.delta"
	ToolStart      Kind = "tool.start"
	ToolEnd        Kind = "tool.end"
	CallBlocked    Kind = "call.blocked"
	Steered        Kind = "steered"
	AgentStart     Kind = "agent.start"
	AgentEnd       Kind = "agent.end"
	BackgroundDone Kind = "background.done"
	TurnEnd        Kind = "turn.end"
	Notice         Kind = "notice"
	Compacting     Kind = "compacting"
	Retrying       Kind = "retrying"
)

type Call struct {
	ID   string
	Name string
	Args json.RawMessage
}

type Result struct {
	Content string
	IsError bool
	Diff    string
	By      string
}

type Usage struct {
	In, Out    int
	Cost       float64
	Context    int
	ContextMax int
}

type Event struct {
	Kind   Kind
	Agent  string
	Title  string
	Text   string
	Call   *Call
	Result *Result
	Reason string
	End    string
	Err    error
	Child  string
}

const (
	EndDone      = "done"
	EndCancelled = "cancelled"
	EndError     = "error"
	EndBlocked   = "blocked"
)

type InputKind int

const (
	Message InputKind = iota
	Bang
	Command
)

type Input struct {
	Kind    InputKind
	Text    string
	Blocks  []model.Block
	Command string
	Arg     string
	Agent   string
}

type Builtin struct {
	Name string
	Help string
}

var Commands = []Builtin{
	{"/model", "switch to another model alias, or a provider/model"},
	{"/compact", "summarize the session to free context"},
	{"/tree", "go back to an earlier message; the old branch stays"},
	{"/fork", "copy the session up to a message into a new one"},
	{"/rewind", "undo the last turn's file changes"},
	{"/resume", "open an earlier session in this directory"},
	{"/new", "start a fresh session"},
	{"/init", "set this repo up: .waffle/ and a complete AGENTS.md (or the existing WAFFLE.md, CLAUDE.md) written from the code"},
	{"/copy", "copy the last reply to the clipboard"},
	{"/memory", "what Waffle remembers about you and this repo"},
	{"/jobs", "agents and background commands, running and done"},
	{"/stop", "stop a job by id, or every running one"},
	{"/tools", "every tool, with MCP servers and their state"},
	{"/mcp", "MCP servers: login, logout or enable one"},
	{"/trust", "show this repo's trust list"},
	{"/help", "keys and commands"},
	{"/exit", "quit"},
}

func IsCommand(name string) bool {
	for _, c := range Commands {
		if c.Name == name {
			return true
		}
	}
	return false
}

func Parse(text, cwd string) Input {
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "!") {
		return Input{Kind: Bang, Text: strings.TrimSpace(trimmed[1:])}
	}
	if strings.HasPrefix(trimmed, "/") {
		if cmd, arg, _ := strings.Cut(trimmed, " "); IsCommand(cmd) {
			return Input{Kind: Command, Command: cmd, Arg: strings.TrimSpace(arg)}
		}
	}
	return ParseMessage(text, cwd)
}

func Expanded(typed, text, cwd string) Input {
	in := ParseMessage(typed, cwd)
	in.Text, in.Agent = text, ""
	in.Blocks[0].Text = strings.TrimRight(text, "\n ")
	return in
}

func ParseMessage(text, cwd string) Input {
	trimmed := strings.TrimSpace(text)
	in := Input{Kind: Message, Text: text}
	var attach []model.Block
	for _, w := range strings.Fields(text) {
		if strings.HasPrefix(w, "@") && len(w) > 1 && in.Agent == "" && strings.HasPrefix(trimmed, w) {
			in.Agent = strings.TrimRight(w[1:], ",:;.")
		}
		if !strings.HasPrefix(w, "&") || len(w) < 2 {
			continue
		}
		p := strings.TrimRight(w[1:], ",;:)")
		abs := resolveAttach(p, cwd)
		if st, err := os.Stat(abs); err != nil || st.IsDir() {
			stripped := strings.TrimRight(p, ".")
			if stripped == "" || stripped == p {
				continue
			}
			abs = resolveAttach(stripped, cwd)
			if st, err = os.Stat(abs); err != nil || st.IsDir() {
				continue
			}
		}
		if _, err := config.Own(abs, ""); err != nil {
			continue
		}
		if mt := model.ImageType(abs); mt != "" {
			b, err := os.ReadFile(abs)
			if err != nil {
				continue
			}
			attach = append(attach, model.Block{Type: model.Image, MediaType: mt, Data: base64.StdEncoding.EncodeToString(b), Path: abs})
			continue
		}
		f, err := os.Open(abs)
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(f, 100001))
		f.Close()
		if err != nil {
			continue
		}
		content := string(b)
		if len(content) > 100000 {
			n := 100000
			for n > 0 && !utf8.RuneStart(content[n]) {
				n--
			}
			content = content[:n] + "\n[… cut at 100000 bytes]"
		}
		attach = append(attach, model.Block{Type: model.Text, Text: fmt.Sprintf("<attached_file path=%q>\n%s\n</attached_file>", abs, content), Path: abs})
	}
	text = strings.TrimRight(text, "\n ")
	in.Blocks = append([]model.Block{{Type: model.Text, Text: text}}, attach...)
	return in
}

func resolveAttach(p, cwd string) string {
	abs := p
	if strings.HasPrefix(abs, "~/") {
		h, _ := os.UserHomeDir()
		abs = filepath.Join(h, abs[2:])
	}
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(cwd, abs)
	}
	return abs
}

func Summary(name string, args json.RawMessage) string {
	var m map[string]any
	_ = json.Unmarshal(args, &m)
	get := func(k string) string {
		if v, ok := m[k]; ok {
			switch t := v.(type) {
			case string:
				return t
			default:
				b, _ := json.Marshal(t)
				return string(b)
			}
		}
		return ""
	}
	var s string
	switch name {
	case "bash":
		s = get("command")
		if get("background") == "true" {
			s += "  (background)"
		}
	case "read", "write", "edit":
		s = shortPath(get("path"))
		if o := get("offset"); o != "" {
			s += ":" + o
		}
	case "glob":
		s = get("pattern")
		if p := get("path"); p != "" {
			s += " in " + shortPath(p)
		}
	case "grep":
		s = get("pattern")
		if g := get("glob"); g != "" {
			s += " (" + g + ")"
		}
		if p := get("path"); p != "" {
			s += " in " + shortPath(p)
		}
	case "web_search":
		s = get("query")
	case "web_fetch":
		s = get("url")
		if q := get("question"); q != "" {
			s += " · " + q
		}
	case "skill_load":
		s = get("name")
	case "mcp_tools":
		var in struct {
			Names []string `json:"names"`
		}
		_ = json.Unmarshal(args, &in)
		s = strings.Join(in.Names, ", ")
	case "skill_list":
		s = get("query")
	case "agent":
		s = "@" + get("name") + " " + get("description")
	case "memory":
		s = get("action") + " " + get("text")
	case "recall":
		s = get("query")
		if id := get("session"); id != "" {
			s = "session " + id
		}
	case "jobs":
		s = strings.TrimSpace(get("action") + " " + get("id"))
		if msg := get("message"); msg != "" {
			s += " · " + msg
		}
	case "todo":
		var in struct {
			Items []struct{ Status string } `json:"items"`
		}
		_ = json.Unmarshal(args, &in)
		done := 0
		for _, it := range in.Items {
			if it.Status == "done" {
				done++
			}
		}
		s = fmt.Sprintf("%d of %d done", done, len(in.Items))
	default:
		var parts []string
		for _, v := range m {
			if t, ok := v.(string); ok && t != "" {
				parts = append(parts, t)
			}
		}
		sort.Strings(parts)
		s = strings.Join(parts, " · ")
		if s == "" && len(m) > 0 {
			s = string(args)
		}
	}
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func shortPath(p string) string {
	if p == "" {
		return p
	}
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(wd, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return rel
		}
	}
	if h, err := os.UserHomeDir(); err == nil {
		if p == h {
			return "~"
		}
		if strings.HasPrefix(p, h+string(filepath.Separator)) {
			return "~" + p[len(h):]
		}
	}
	return p
}
