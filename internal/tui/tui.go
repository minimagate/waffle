package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/minimagate/waffle/internal/client"
	wm "github.com/minimagate/waffle/internal/model"
	"github.com/minimagate/waffle/internal/session"
	"github.com/minimagate/waffle/internal/turn"
)

type Options struct {
	Warnings []string
	Version  string
	Cwd      string
	Resumed  bool
	DataDir  string
	Prefill  string
	Thinking int
	Recap    time.Duration
	Resume   string
	Pick     bool
}

type eventsMsg []client.Event
type tickMsg time.Time

type model struct {
	eng *turn.Engine
	opt Options
	th  theme
	md  markdown

	width, height int
	focused       bool
	started       bool
	quitAt        time.Time
	next          []string
	sent          map[string][]string
	returned      int
	titles        map[string]string
	term          terminalStatus

	out           transcript
	intro         bool
	recap         recapState
	introAt       time.Time
	live          liveTurn
	compactCancel context.CancelFunc
	lastFull      block

	input   textarea.Model
	history history
	search  search
	pastes  pastes
	files   fileIndex
	menu    *menu
	picker  *picker
	saying  saying
}

func Run(eng *turn.Engine, opt Options) (int, []string) {
	m := newModel(eng, opt)
	fmt.Print(clearAll)
	out := &syncedOutput{File: os.Stdout}
	_, err := tea.NewProgram(m, tea.WithOutput(out), tea.WithEnvironment(ResumeEnv(opt.Resume))).Run()
	out.release()
	for _, id := range m.live.agentOrder {
		fmt.Print(ansi.ClearProgramStatusID(agentRecord(id)))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 1, nil
	}
	if m.next == nil {
		clearResume(opt.Resume)
		if len(eng.Session().Messages()) > 0 {
			fmt.Println(m.th.faint.Render("Resume this session with: waffle -r " + eng.Session().ID))
		}
	}
	return 0, m.next
}

func newModel(eng *turn.Engine, opt Options) *model {
	m := &model{
		eng:     eng,
		opt:     opt,
		width:   80,
		height:  24,
		focused: true,
		input:   newInput(),
		saying:  newSaying(opt.DataDir),
		history: loadHistory(opt.DataDir),
		files:   fileIndex{root: eng.Repo().Root, cwd: opt.Cwd},
		live:    liveTurn{tools: map[string]*client.Call{}, agents: map[string]*liveAgent{}},
		sent:    map[string][]string{},
		titles:  map[string]string{},
	}
	m.term.title = eng.Session().LastMarker(session.MarkTitle, "")
	m.setTheme(true)
	if opt.Prefill != "" {
		m.input.SetValue(opt.Prefill)
	}
	return m
}

func (m *model) setTheme(dark bool) {
	m.th = newTheme(dark)
	m.input.SetStyles(m.th.inputStyles())
	m.input.Focus()
}

func (m *model) tierName() string { return tierLabel(m.eng.Model()) }

func tierLabel(md *wm.Model) string {
	if md.Tier == "" {
		return md.ID
	}
	return strings.ToUpper(md.Tier[:1]) + md.Tier[1:]
}

func (m *model) print(b block) {
	if m.intro {
		m.intro = false
		m.out.add(m.headerBlock())
	}
	m.out.add(b)
}

func (m *model) busy() bool {
	return m.live.working || m.live.compacting || len(m.live.order) > 0 || len(m.live.agents) > 0
}

func (m *model) Init() tea.Cmd {
	var title tea.Cmd
	if m.opt.Resumed {
		title = m.askTitle()
	}
	return tea.Batch(m.wait(), m.tick(), tea.RequestBackgroundColor, title)
}

func (m *model) tick() tea.Cmd {
	every := time.Second
	if m.busy() || m.shimmering() || m.saying.fading() {
		every = workFrame
	}
	return tea.Tick(every, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) wait() tea.Cmd {
	ch := m.eng.Events()
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return nil
		}
		batch := eventsMsg{ev}
		for len(batch) < 256 {
			select {
			case e, ok := <-ch:
				if !ok {
					return batch
				}
				batch = append(batch, e)
			default:
				return batch
			}
		}
		return batch
	}
}

func (m *model) start() {
	if m.started {
		return
	}
	m.started = true
	m.saying.next()
	if m.opt.Pick {
		defer m.pickSession()
	}
	if len(m.opt.Warnings) == 0 && !m.opt.Resumed {
		m.intro, m.introAt = true, time.Now()
		return
	}
	m.print(m.headerBlock())
	for _, w := range m.opt.Warnings {
		m.print(m.noteBlock(w))
	}
	if m.opt.Resumed {
		m.printResume()
	}
}

func (m *model) printResume() {
	msgs := m.eng.Session().Messages()
	for _, msg := range msgs[max(0, len(msgs)-6):] {
		switch {
		case msg.Role == wm.User && msg.Said() != "":
			m.print(m.userBlock(msg.Said()))
		case msg.Role == wm.Assistant && msg.Text() != "":
			m.print(m.replyBlock(msg.Text(), true))
		}
	}
	m.print(m.noteBlock("resumed " + m.eng.Session().ID))
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		changed := m.th.dark != msg.IsDark()
		m.setTheme(msg.IsDark())
		m.live.view = liveView{}
		if changed && m.started {
			cmds = append(cmds, m.out.forceReflow(m.width))
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.input.SetWidth(max(10, m.width-gutterWidth-1))
		m.start()
		cmds = append(cmds, m.out.resized(m.width))
	case reflowMsg:
		cmds = append(cmds, m.out.reflow(msg, m.width))
	case tea.FocusMsg:
		m.focused = true
		m.seen()
	case tea.BlurMsg:
		m.focused = false
	case printedMsg:
		m.out.printed()
	case tickMsg:
		if m.intro {
			m.saying.drift()
		}
		cmds = append(cmds, m.tick(), m.maybeRecap())
	case recapMsg:
		m.onRecap(msg)
	case titleMsg:
		m.onTitle(msg)
	case eventsMsg:
		for _, ev := range msg {
			cmds = append(cmds, m.onEvent(ev))
		}
		cmds = append(cmds, m.wait())
	case noteMsg:
		m.print(m.noteBlock(string(msg)))
	case compactedMsg:
		if m.compactCancel != nil {
			m.compactCancel()
			m.compactCancel = nil
		}
		if !m.live.working {
			m.live.compacting = false
		}
		if msg.err != nil {
			m.print(m.noteBlock("compaction: " + msg.err.Error()))
		}
	case bangMsg:
		if msg.err != nil {
			m.print(m.noteBlock(msg.err.Error()))
		} else {
			m.print(m.outputBlock(msg.out))
			m.lastFull = m.fullBlock(msg.out)
		}
	case tea.PasteMsg:
		if m.picker == nil && !m.search.on {
			m.input.InsertString(m.pastes.add(msg.Content))
			m.updateMenu()
		}
	case tea.KeyPressMsg:
		if !m.recap.idle.IsZero() && !m.recap.asked {
			m.recap.idle = time.Now()
		}
		m.seen()
		cmds = append(cmds, m.onKeyPress(msg))
	default:
		var c tea.Cmd
		m.input, c = m.input.Update(msg)
		cmds = append(cmds, c)
	}
	cmds = append(cmds, m.out.flush(m.width))
	return m, tea.Batch(cmds...)
}

func (m *model) onKeyPress(k tea.KeyPressMsg) tea.Cmd {
	if m.picker != nil {
		return m.onPickerKey(k)
	}
	if m.search.on {
		m.onSearchKey(k)
		m.updateMenu()
		return nil
	}
	if c, handled := m.onMenuKey(k); handled {
		return c
	}
	if c, handled := m.onKey(k); handled {
		m.updateMenu()
		return c
	}
	var c tea.Cmd
	m.input, c = m.input.Update(k)
	m.updateMenu()
	return c
}
