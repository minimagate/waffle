package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/michelangelogubinelli/waffle/internal/agent"
	"github.com/michelangelogubinelli/waffle/internal/client"
	wm "github.com/michelangelogubinelli/waffle/internal/model"
)

const statusWidth = 120

type titleMsg string

type terminalStatus struct {
	title   string
	titling bool
	ended   tea.ProgramState
	said    string
	block   string
}

func (m *model) programStatus() *tea.ProgramStatus {
	st := &tea.ProgramStatus{App: "waffle", State: tea.ProgramStateIdle}
	switch {
	case m.busy():
		st.State, st.Message = tea.ProgramStateWorking, m.doing()
	case m.live.blocked:
		st.State, st.Kind, st.Message = tea.ProgramStateBlocked, tea.ProgramStatusKindPermission, m.term.block
	case m.term.ended != "":
		st.State, st.Message = m.term.ended, m.term.said
	}
	st.Message = clip(oneLine(st.Message), statusWidth)
	return st
}

func (m *model) doing() string {
	l := &m.live
	if n := len(l.order); n > 0 {
		c := l.tools[l.order[n-1]].call
		return m.toolTitle(c.Name) + " " + sanitize(client.Summary(c.Name, c.Args), true)
	}
	switch {
	case l.compacting:
		return "Compacting the conversation"
	case l.todo != "":
		return l.todo
	}
	for _, id := range l.agentOrder {
		a := l.agents[id]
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
		m.term.ended, m.term.said = tea.ProgramStateDone, lastSaid(m.eng.Session().Messages())
	case client.EndError:
		m.term.ended, m.term.said = tea.ProgramStateError, errText(err)
	default:
		m.term.ended, m.term.said = "", ""
	}
}

func (m *model) seen() { m.term.ended, m.term.said = "", "" }

func lastSaid(msgs []wm.Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == wm.Assistant {
			if t := firstLine(msgs[i].Text()); t != "" {
				return strings.NewReplacer("**", "", "`", "", "__", "").Replace(sanitize(t, true))
			}
		}
	}
	return "Done"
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
