package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/minimagate/waffle/internal/agent"
	"github.com/minimagate/waffle/internal/client"
	wm "github.com/minimagate/waffle/internal/model"
)

const statusWidth = 120

type titleMsg string

type terminalStatus struct {
	title   string
	titling bool
	ended   tea.ProgramState
	asks    bool
	said    string
	block   string
}

func (m *model) programStatus() *tea.ProgramStatus {
	st := &tea.ProgramStatus{App: "waffle", State: tea.ProgramStateIdle}
	switch {
	case m.busy():
		st.State, st.Message = tea.ProgramStateWorking, m.doing()
	case m.term.ended == tea.ProgramStateError:
		st.State, st.Message = m.term.ended, m.term.said
	case m.live.blocked:
		st.State, st.Kind, st.Message = tea.ProgramStateBlocked, tea.ProgramStatusKindPermission, m.term.block
	case m.term.asks:
		st.State, st.Kind, st.Message = tea.ProgramStateBlocked, tea.ProgramStatusKindQuestion, m.term.said
	case m.term.ended != "":
		st.State, st.Message = m.term.ended, m.term.said
	}
	st.Message = clip(oneLine(st.Message), statusWidth)
	return st
}

func (m *model) doing() string {
	l := &m.live
	if n := len(l.order); n > 0 {
		if c := l.tools[l.order[n-1]]; c != nil {
			return m.toolTitle(c.Name) + " " + sanitize(client.Summary(c.Name, c.Args), true)
		}
	}
	switch {
	case l.compacting:
		return "Compacting the conversation"
	case l.todo != "":
		return l.todo
	}
	for _, id := range l.agentOrder {
		a := l.agents[id]
		if a == nil {
			continue
		}
		if a.title == "" {
			return agent.DisplayName(a.name) + " is working"
		}
		return agent.DisplayName(a.name) + ": " + a.title
	}
	if l.stream.Len() > 0 {
		return "Writing"
	}
	return "Thinking"
}

func (m *model) windowTitle() string {
	if m.term.title != "" {
		return m.term.title
	}
	return "Waffle · " + m.eng.Repo().Name
}

func (m *model) programResume() *tea.ProgramResume {
	return &tea.ProgramResume{Args: []string{"waffle", "-r", m.eng.Session().ID}, Dir: m.opt.Cwd}
}

func (m *model) askTitle() tea.Cmd {
	if m.term.title != "" || m.term.titling {
		return nil
	}
	m.term.titling = true
	eng := m.eng
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		text, _ := eng.Title(ctx)
		return titleMsg(text)
	}
}

func (m *model) onTitle(msg titleMsg) {
	m.term.titling = false
	m.term.title = clip(oneLine(sanitize(firstLine(string(msg)), true)), 60)
}

func (m *model) turnEnded(end string, err error) {
	switch end {
	case client.EndDone:
		m.seen()
		m.term.ended = tea.ProgramStateDone
		m.term.said, m.term.asks = lastSaid(m.eng.Session().Messages())
	case client.EndError:
		m.seen()
		m.term.ended, m.term.said = tea.ProgramStateError, errText(err)
	default:
		m.seen()
	}
}

func (m *model) seen() { m.term.ended, m.term.said, m.term.asks = "", "", false }

var unmark = strings.NewReplacer("**", "", "`", "", "__", "")

func lastSaid(msgs []wm.Message) (string, bool) {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role != wm.Assistant {
			continue
		}
		text := strings.TrimSpace(msgs[i].Text())
		if text == "" {
			continue
		}
		if q := question(text); q != "" {
			return unmark.Replace(sanitize(q, true)), true
		}
		return unmark.Replace(sanitize(firstLine(text), true)), false
	}
	return "Done", false
}

func question(text string) string {
	lines := strings.Split(text, "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if !strings.HasSuffix(strings.TrimRight(last, "*_)` "), "?") {
		return ""
	}
	start := 0
	for i := len(last) - 2; i > 0; i-- {
		if strings.ContainsRune(".!?", rune(last[i])) && last[i+1] == ' ' {
			start = i + 2
			break
		}
	}
	return strings.TrimLeft(last[start:], "-*> ")
}

func agentRecord(child string) string {
	seg := []byte(child)
	for i, c := range seg {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("_.+-", c) >= 0) {
			seg[i] = '-'
		}
	}
	if len(seg) > 32 {
		seg = seg[len(seg)-32:]
	}
	if len(seg) == 0 {
		seg = []byte("agent")
	}
	return "agent/" + string(seg)
}

func (m *model) agentStatus(child string, a *liveAgent, state tea.ProgramState, msg string) tea.Cmd {
	id := agentRecord(child)
	if state == tea.ProgramStateClear {
		return tea.Raw(ansi.ClearProgramStatusID(id))
	}
	if msg == "" {
		msg = a.title
	}
	return tea.Raw(ansi.SetProgramStatus(tea.ProgramStatus{
		ID: id, State: state, Title: agent.DisplayName(a.name), Message: clip(oneLine(msg), statusWidth),
	}))
}

func TakeResumeToken() string {
	token := os.Getenv(ansi.ProgramResumeTokenEnv)
	_ = os.Unsetenv(ansi.ProgramResumeTokenEnv)
	return token
}

func ResumeEnv(token string) []string {
	env := os.Environ()
	if token != "" {
		env = append(env, ansi.ProgramResumeTokenEnv+"="+token)
	}
	return env
}

func clearResume(token string) {
	if token != "" {
		fmt.Print(ansi.ClearProgramResume(token, os.Getpid(), time.Now()))
	}
}
