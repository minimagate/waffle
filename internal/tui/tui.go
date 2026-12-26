package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/michelangelogubinelli/waffle/internal/client"
	"github.com/michelangelogubinelli/waffle/internal/delight"
	"github.com/michelangelogubinelli/waffle/internal/guard"
	wm "github.com/michelangelogubinelli/waffle/internal/model"
	"github.com/michelangelogubinelli/waffle/internal/turn"
)

type Options struct {
	Warnings []string
	Version  string
	Cwd      string
	Resumed  bool
	DataDir  string
	Prefill  string
}

type eventsMsg []client.Event
type tickMsg time.Time
type printedMsg struct{}
type doneMsg struct{ text string }

type liveTool struct {
	call  *client.Call
	start time.Time
}

type liveAgent struct {
	name  string
	task  string
	start time.Time
	last  []string
}

type model struct {
	eng   *turn.Engine
	opt   Options
	th    theme
	md    markdown
	input textarea.Model

	width, height int
	focused       bool
	headlessLike  bool

	started  bool
	working  bool
	turnAt   time.Time
	word     string
	wordAt   time.Time
	frame    int
	stream   strings.Builder
	reason   strings.Builder
	tools    map[string]*liveTool
	order    []string
	agents   map[string]*liveAgent
	hadError bool
	moment   delight.Moment
	greeting string
	endKind  string
	endAt    time.Time
	lastFull string
	quitAt   time.Time
	blocked  bool

	queue    []string
	printing bool

	history    []string
	histIdx    int
	draft      string
	searching  bool
	searchQ    string
	searchSkip int
	pastes     map[string]string
	pasteN     int
	menu       *menu
	picker     *picker
	files      []string
	next       []string
	field      *delight.Field
}

func Run(eng *turn.Engine, opt Options) (int, []string) {
	m := newModel(eng, opt)
	p := tea.NewProgram(m)
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 1, nil
	}
	delight.Save(opt.DataDir, eng.Repo().Name, m.greeting, time.Now())
	return 0, m.next
}

func newModel(eng *turn.Engine, opt Options) *model {
	ta := textarea.New()
	ta.Prompt = ""
	ta.ShowLineNumbers = false
	ta.SetHeight(1)
	ta.DynamicHeight = true
	ta.MaxHeight = 10
	ta.CharLimit = 0
	km := textarea.DefaultKeyMap()
	km.InsertNewline = key.NewBinding(key.WithKeys("shift+enter", "ctrl+j"))
	km.TransposeCharacterBackward = key.NewBinding(key.WithKeys())
	ta.KeyMap = km
	ta.Focus()
	m := &model{
		eng:     eng,
		opt:     opt,
		input:   ta,
		width:   80,
		height:  24,
		focused: true,
		tools:   map[string]*liveTool{},
		agents:  map[string]*liveAgent{},
	}
	m.moment = delight.Remember(opt.DataDir, eng.Repo().Name, time.Now())
	m.greeting = delight.Greeting(m.moment, opt.DataDir)
	m.field = delight.NewField(m.moment)
	m.setTheme(true)
	m.loadHistory()
	if opt.Prefill != "" {
		m.input.SetValue(opt.Prefill)
	}
	return m
}

func (m *model) setTheme(dark bool) {
	m.th = newTheme(dark)
	st := textarea.DefaultStyles(dark)
	bg := m.th.boxBg
	for _, s := range []*textarea.StyleState{&st.Focused, &st.Blurred} {
		s.Base = lipgloss.NewStyle().Background(bg)
		s.Text = lipgloss.NewStyle().Background(bg)
		s.CursorLine = lipgloss.NewStyle().Background(bg)
		s.EndOfBuffer = lipgloss.NewStyle().Background(bg)
		s.Placeholder = s.Placeholder.Background(bg)
		s.Prompt = lipgloss.NewStyle().Background(bg)
	}
	m.input.SetStyles(st)
}

func (m *model) tierName() string { return m.eng.Model().Label() }

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.wait(), tick(), tea.RequestBackgroundColor)
}

func tick() tea.Cmd {
	return tea.Tick(80*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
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

func (m *model) print(s string) {
	m.queue = append(m.queue, s)
}

func (m *model) flush() tea.Cmd {
	if m.printing || len(m.queue) == 0 {
		return nil
	}
	text := strings.Join(m.queue, "\n\n") + "\n"
	m.queue = nil
	m.printing = true
	return tea.Sequence(tea.Println(text), func() tea.Msg { return printedMsg{} })
}

func (m *model) start() {
	if m.started {
		return
	}
	m.started = true
	m.print(m.header())
	for _, w := range m.opt.Warnings {
		m.print(m.th.faint.Render("· " + w))
	}
	if m.opt.Resumed {
		m.printResume()
	}
}

func (m *model) printResume() {
	msgs := m.eng.Session().Messages()
	shown := 0
	for i := len(msgs) - 1; i >= 0 && shown < 6; i-- {
		shown++
	}
	for _, msg := range msgs[len(msgs)-shown:] {
		switch msg.Role {
		case wm.User:
			if t := msg.Text(); t != "" && !strings.HasPrefix(t, "<waffle>") {
				m.print(m.renderUser(t))
			}
		case wm.Assistant:
			if t := msg.Text(); t != "" {
				m.print(m.renderAssistant(t, ""))
			}
		}
	}
	m.print(m.th.faint.Render(fmt.Sprintf("· resumed %s", m.eng.Session().ID)))
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.setTheme(msg.IsDark())
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.input.SetWidth(max(10, m.width-4))
		if !m.started {
			m.start()
		}
	case tea.FocusMsg:
		m.focused = true
	case tea.BlurMsg:
		m.focused = false
	case printedMsg:
		m.printing = false
	case tickMsg:
		m.frame++
		if m.focused && m.width >= 60 {
			m.field.Resize(m.width, 1)
			m.field.Step()
		}
		if m.working && time.Since(m.wordAt) > 3*time.Second {
			m.word = delight.Word(m.word)
			m.wordAt = time.Now()
		}
		cmds = append(cmds, tick())
	case eventsMsg:
		for _, ev := range msg {
			if c := m.onEvent(ev); c != nil {
				cmds = append(cmds, c)
			}
		}
		cmds = append(cmds, m.wait())
	case doneMsg:
		if msg.text != "" {
			m.print(msg.text)
		}
	case tea.PasteMsg:
		if m.picker == nil && !m.searching {
			m.onPaste(msg.Content)
			m.updateMenu()
		}
	case tea.KeyPressMsg:
		if m.picker != nil {
			cmds = append(cmds, m.onPickerKey(msg))
			break
		}
		if m.searching {
			cmds = append(cmds, m.onSearchKey(msg))
			break
		}
		if c, handled := m.onMenuKey(msg); handled {
			cmds = append(cmds, c)
			break
		}
		if c, handled := m.onKey(msg); handled {
			cmds = append(cmds, c)
			break
		}
		var c tea.Cmd
		m.input, c = m.input.Update(msg)
		cmds = append(cmds, c)
		m.updateMenu()
	default:
		var c tea.Cmd
		m.input, c = m.input.Update(msg)
		cmds = append(cmds, c)
	}
	if !m.started && m.width > 0 {
		m.start()
	}
	cmds = append(cmds, m.flush())
	return m, tea.Batch(cmds...)
}

func (m *model) onKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	switch k.String() {
	case "enter":
		return m.submit(false), true
	case "alt+enter":
		return m.submit(true), true
	case "esc":
		if m.working {
			m.eng.Cancel()
		}
		return nil, true
	case "shift+tab":
		if m.eng.Mode() == guard.Auto {
			m.eng.SetMode(guard.Plan)
		} else {
			m.eng.SetMode(guard.Auto)
		}
		return nil, true
	case "up":
		if m.historyMove(-1) {
			return nil, true
		}
	case "down":
		if m.historyMove(1) {
			return nil, true
		}
	case "ctrl+r":
		m.searching, m.searchQ, m.searchSkip = true, "", 0
		return nil, true
	case "ctrl+o":
		if m.lastFull != "" {
			m.print(m.lastFull)
		}
		return nil, true
	case "ctrl+y", "ctrl+t":
		if err := m.eng.Override(k.String() == "ctrl+t"); err != nil {
			m.print(m.th.faint.Render("· " + err.Error()))
		} else {
			m.blocked = false
		}
		return nil, true
	case "ctrl+c":
		if m.input.Value() != "" {
			m.input.Reset()
			return nil, true
		}
		if m.working {
			m.eng.Cancel()
			return nil, true
		}
		if time.Since(m.quitAt) < 2*time.Second {
			return tea.Quit, true
		}
		m.quitAt = time.Now()
		return nil, true
	case "ctrl+d":
		if m.input.Value() == "" {
			return tea.Quit, true
		}
	}
	return nil, false
}

func (m *model) submit(followUp bool) tea.Cmd {
	raw := strings.TrimSpace(m.input.Value())
	if raw == "" {
		return nil
	}
	m.input.Reset()
	m.menu = nil
	m.addHistory(raw)
	text := m.expandPastes(raw)
	m.pastes = nil
	in := client.Parse(text, m.eng.Session().Meta.Cwd)
	switch in.Kind {
	case client.Command:
		return m.command(in)
	case client.Bang:
		m.print(m.renderUser("!" + in.Text))
		eng := m.eng
		return func() tea.Msg {
			out, err := eng.Bang(context.Background(), in.Text)
			if err != nil {
				return doneMsg{text: "· " + err.Error()}
			}
			body, more := collapse(out, 8)
			s := indent(m.th.dim.Render(body), "  ⎿ ", "    ")
			if more > 0 {
				s += "\n" + m.th.faint.Render(fmt.Sprintf("    … %d more lines", more))
			}
			return doneMsg{text: s}
		}
	}
	if m.working {
		if followUp {
			m.eng.FollowUp(in)
			m.print(m.th.faint.Render("· queued: " + clip(text, m.width-12)))
		} else {
			m.eng.Submit(in)
			m.print(m.th.faint.Render("· steering: " + clip(text, m.width-14)))
		}
		return nil
	}
	m.print(m.renderUser(raw))
	m.eng.Submit(in)
	return nil
}

func (m *model) command(in client.Input) tea.Cmd {
	note := func(s string) { m.print(m.th.faint.Render("· " + s)) }
	switch in.Command {
	case "/exit":
		return tea.Quit
	case "/help":
		note("enter send · shift+enter newline · esc interrupt · shift+tab auto/plan · ctrl+o expand · ctrl+y/ctrl+t allow blocked · !cmd run yourself · &file attach · @agent")
		note("/model · /compact · /tree · /fork · /rewind · /resume · /new · /trust · /exit · ctrl+r search history")
	case "/model":
		if in.Arg == "" {
			m.pickTier()
			return nil
		}
		if err := m.eng.SetTier(context.Background(), in.Arg); err != nil {
			note(err.Error())
			return nil
		}
		note("now on " + titleCase(m.tierName()))
	case "/compact":
		if m.working {
			note("waffle is working; press esc first")
			return nil
		}
		eng := m.eng
		return func() tea.Msg {
			if err := eng.Compact(context.Background()); err != nil {
				return doneMsg{text: m.th.faint.Render("· compaction: " + err.Error())}
			}
			return nil
		}
	case "/rewind":
		r, err := m.eng.Rewind()
		if err != nil {
			note(err.Error())
			return nil
		}
		note(fmt.Sprintf("rewound before %q · restored %d files", clip(r.Text, 50), len(r.Restored)))
		m.input.SetValue(r.Text)
	case "/tree":
		m.pickTree(false)
	case "/fork":
		m.pickTree(true)
	case "/resume":
		m.pickSession()
	case "/new":
		if m.working {
			note("waffle is working; press esc first")
			return nil
		}
		m.next = []string{}
		return tea.Quit
	case "/trust":
		b, err := os.ReadFile(m.eng.TrustPath())
		if err != nil {
			note("nothing trusted in this repo yet · ctrl+t on a blocked call adds it")
			return nil
		}
		m.print(m.th.dim.Render(shortHome(m.eng.TrustPath())) + "\n" + m.th.faint.Render(strings.TrimSpace(string(b))))
	default:
		note(in.Command + " is not available")
	}
	return nil
}

func (m *model) flushText() {
	if t := strings.TrimSpace(m.reason.String()); t != "" {
		one := strings.Join(strings.Fields(t), " ")
		m.print(m.th.faint.Italic(true).Render("∴ " + clip(one, m.width-4)))
		m.lastFull = m.th.faint.Render(t)
	}
	m.reason.Reset()
	if t := strings.TrimSpace(m.stream.String()); t != "" {
		m.print(m.renderAssistant(t, ""))
	}
	m.stream.Reset()
}

func (m *model) onEvent(ev client.Event) tea.Cmd {
	if ev.Agent != "" {
		m.onAgentEvent(ev)
		return nil
	}
	switch ev.Kind {
	case client.TurnStart:
		m.working = true
		m.turnAt = time.Now()
		m.word = delight.Word(m.word)
		m.wordAt = time.Now()
		m.hadError = false
		m.blocked = false
	case client.TextDelta:
		if m.reason.Len() > 0 && m.stream.Len() == 0 {
			t := strings.TrimSpace(m.reason.String())
			m.reason.Reset()
			if t != "" {
				one := strings.Join(strings.Fields(t), " ")
				m.print(m.th.faint.Italic(true).Render("∴ " + clip(one, m.width-4)))
				m.lastFull = m.th.faint.Render(t)
			}
		}
		m.stream.WriteString(ev.Text)
	case client.ReasoningDelta:
		m.reason.WriteString(ev.Text)
	case client.ToolStart:
		m.flushText()
		if ev.Call.Name == "agent" {
			return nil
		}
		m.tools[ev.Call.ID] = &liveTool{call: ev.Call, start: time.Now()}
		m.order = append(m.order, ev.Call.ID)
	case client.ToolEnd:
		m.dropTool(ev.Call.ID)
		if ev.Call.Name == "agent" {
			if ev.Result.IsError {
				m.print(m.th.bad.Render("✗ agent ") + m.th.dim.Render(clip(ev.Result.Content, m.width-10)))
			}
			return nil
		}
		if ev.Result.IsError {
			m.hadError = true
		}
		m.print(m.renderTool(ev.Call, ev.Result))
		m.lastFull = ev.Result.Content
		if ev.Result.Diff != "" {
			m.lastFull = m.renderDiffFull(ev.Result.Diff)
		}
	case client.CallBlocked:
		m.flushText()
		m.dropTool(ev.Call.ID)
		m.blocked = true
		m.print(m.renderBlocked(ev.Call, ev.Reason))
	case client.AgentStart:
	case client.AgentEnd:
	case client.Notice:
		m.flushText()
		m.print(m.th.faint.Render("· " + ev.Text))
	case client.Compacting:
		m.word = "compacting"
	case client.BackgroundDone:
		m.print(m.th.faint.Render(fmt.Sprintf("· background finished (%s): %s", ev.Reason, clip(ev.Text, m.width-30))))
	case client.TurnEnd:
		m.flushText()
		m.working = false
		m.tools = map[string]*liveTool{}
		m.order = nil
		elapsed := time.Since(m.turnAt)
		switch ev.End {
		case client.EndError:
			m.print(m.th.bad.Render("✗ " + errText(ev.Err)))
			m.endKind, m.endAt = "burnt", time.Now()
		case client.EndCancelled:
			m.print(m.th.faint.Render("· interrupted"))
		case client.EndDone:
			if elapsed > 45*time.Second && !m.hadError {
				m.endKind, m.endAt = "syrup", time.Now()
			}
		}
		if !m.focused {
			return tea.Notify("waffle", ifs(ev.End == client.EndError, "stopped with an error", "done in "+m.eng.Repo().Name))
		}
	}
	return nil
}

func (m *model) onAgentEvent(ev client.Event) {
	switch ev.Kind {
	case client.AgentStart:
		m.flushText()
		m.agents[ev.Agent] = &liveAgent{name: ev.Agent, task: ev.Text, start: time.Now()}
	case client.ToolStart:
		if a, ok := m.agents[ev.Agent]; ok {
			a.last = append(a.last, ev.Call.Name+" "+client.Summary(ev.Call.Name, ev.Call.Args))
			if len(a.last) > 3 {
				a.last = a.last[1:]
			}
		}
	case client.CallBlocked:
		m.print(m.renderBlocked(ev.Call, "@"+ev.Agent+": "+ev.Reason))
	case client.AgentEnd:
		a := m.agents[ev.Agent]
		delete(m.agents, ev.Agent)
		dur := ""
		if a != nil {
			dur = fmt.Sprintf(" · %ds", int(time.Since(a.start).Seconds()))
		}
		head := m.th.tierStyle(m.tierName()).Render("◆") + " " + m.th.bold.Render("@"+ev.Agent) + m.th.faint.Render(dur)
		body := m.md.render(strings.TrimSpace(ev.Text), max(20, m.width-4), m.th.dark)
		short, more := collapse(body, 8)
		s := head + "\n" + indent(short, "  ⎿ ", "    ")
		if more > 0 {
			s += "\n" + m.th.faint.Render(fmt.Sprintf("    … %d more lines · ctrl+o", more))
		}
		m.print(s)
		m.lastFull = head + "\n" + indent(body, "    ", "    ")
	}
}

func errText(err error) string {
	if err == nil {
		return "error"
	}
	return err.Error()
}

func (m *model) dropTool(id string) {
	delete(m.tools, id)
	for i, o := range m.order {
		if o == id {
			m.order = append(m.order[:i], m.order[i+1:]...)
			break
		}
	}
}

func (m *model) renderDiffFull(diff string) string {
	saved := m.width
	defer func() { m.width = saved }()
	lines := strings.Count(diff, "\n")
	if lines <= 24 {
		return m.renderDiff(diff)
	}
	var out []string
	for _, chunk := range chunks(diff, 24) {
		out = append(out, m.renderDiff(chunk))
	}
	return strings.Join(out, "\n")
}

func chunks(s string, n int) []string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	var out []string
	for i := 0; i < len(lines); i += n {
		out = append(out, strings.Join(lines[i:min(i+n, len(lines))], "\n"))
	}
	return out
}

func (m *model) View() tea.View {
	if !m.started {
		return tea.NewView("")
	}
	var parts []string
	if s := strings.TrimSpace(m.stream.String()); s != "" {
		wrapped := lipgloss.NewStyle().Width(max(20, m.width-2)).Render(s)
		lines := strings.Split(wrapped, "\n")
		if limit := max(3, m.height-10); len(lines) > limit {
			lines = lines[len(lines)-limit:]
		}
		parts = append(parts, indent(strings.Join(lines, "\n"), "⏺ ", "  "))
	}
	blink := ifs(m.frame/6%2 == 0, "⏺", " ")
	for _, id := range m.order {
		parts = append(parts, m.callLine(m.th.dim.Render(blink), m.tools[id].call))
	}
	for _, a := range m.agents {
		line := m.th.dim.Render(blink) + " " + m.th.bold.Render("@"+a.name) + m.th.dim.Render("("+clip(a.task, m.width-len(a.name)-16)+")") + m.th.faint.Render(fmt.Sprintf(" %ds", int(time.Since(a.start).Seconds())))
		for i, l := range a.last {
			p := "     "
			if i == 0 {
				p = "  ⎿  "
			}
			line += "\n" + m.th.faint.Render(p+clip(l, m.width-6))
		}
		parts = append(parts, line)
	}
	if m.working {
		cook := strings.Join(delight.Cooking3D(m.frame/2).Lines(), "")
		u := m.eng.Usage()
		live := u.Out + m.stream.Len()/4 + m.reason.Len()/4
		word := strings.ToUpper(m.word[:1]) + m.word[1:] + "…"
		meta := fmt.Sprintf(" (%ds · ↓ %s tokens · esc to interrupt)", int(time.Since(m.turnAt).Seconds()), human(live))
		parts = append(parts, cook+" "+word+m.th.dim.Render(meta))
	} else if m.endKind != "" && time.Since(m.endAt) < 3*time.Second {
		parts = append(parts, strings.Join(delight.EndSprite(m.endKind).Lines(), "")+" "+m.th.dim.Render(delight.EndLine(m.endKind)))
	} else {
		m.endKind = ""
	}
	q1, q2 := m.eng.Queued()
	for _, q := range q1 {
		parts = append(parts, m.th.faint.Render("  ⎿  steering: "+clip(q, m.width-18)))
	}
	for _, q := range q2 {
		parts = append(parts, m.th.faint.Render("  ⎿  queued: "+clip(q, m.width-16)))
	}
	parts = append(parts, m.particles())
	switch {
	case m.picker != nil:
		parts = append(parts, m.renderPicker())
	case m.menu != nil:
		parts = append(parts, m.promptBox(), m.renderMenu())
	default:
		parts = append(parts, m.promptBox(), m.status())
	}
	v := tea.NewView(strings.Join(parts, "\n"))
	v.ReportFocus = true
	v.WindowTitle = "waffle · " + m.eng.Repo().Name
	state := tea.ProgramStateIdle
	if m.working {
		state = tea.ProgramStateWorking
	} else if m.blocked {
		state = tea.ProgramStateBlocked
	}
	v.ProgramStatus = &tea.ProgramStatus{State: state, App: "waffle"}
	return v
}

func (m *model) particles() string {
	if m.width < 60 || m.field == nil {
		return ""
	}
	lines := m.field.Render(true)
	if len(lines) == 0 {
		return ""
	}
	return lines[0]
}

func (m *model) promptBox() string {
	bg := lipgloss.NewStyle().Background(m.th.boxBg)
	w := max(20, m.width)
	blank := bg.Render(strings.Repeat(" ", w))
	var body []string
	if m.searching {
		hit := strings.ReplaceAll(m.searchHit(), "\n", " ")
		line := "  search " + m.searchQ + "  " + clip(hit, w-len([]rune(m.searchQ))-14)
		body = []string{bg.Render(line + strings.Repeat(" ", max(0, w-lipgloss.Width(line))))}
	} else {
		for _, l := range strings.Split(m.input.View(), "\n") {
			line := bg.Render("  ") + l
			if pad := w - lipgloss.Width(line); pad > 0 {
				line += bg.Render(strings.Repeat(" ", pad))
			}
			body = append(body, line)
		}
	}
	return blank + "\n" + strings.Join(body, "\n") + "\n" + blank
}

func (m *model) status() string {
	u := m.eng.Usage()
	mode := m.th.auto.Render("auto")
	if m.eng.Mode() == guard.Plan {
		mode = m.th.text.Render("plan")
	}
	pct := 0
	if u.ContextMax > 0 {
		pct = u.Context * 100 / u.ContextMax
	}
	items := []string{mode, titleCase(m.tierName()), fmt.Sprintf("%d%% context", pct), money(u.Cost)}
	if time.Since(m.quitAt) < 2*time.Second {
		items = []string{"press ctrl+c again to exit"}
	}
	for len(items) > 1 && lipgloss.Width(strings.Join(items, " · ")) > m.width-4 {
		items = items[:len(items)-1]
	}
	sep := m.th.faint.Render(" · ")
	for i := 1; i < len(items); i++ {
		items[i] = m.th.dim.Render(items[i])
	}
	return "  " + strings.Join(items, sep)
}

func money(c float64) string {
	if c > 0 && c < 0.01 {
		return fmt.Sprintf("$%.4f", c)
	}
	if c > 0 && c < 0.1 {
		return fmt.Sprintf("$%.3f", c)
	}
	return fmt.Sprintf("$%.2f", c)
}

func human(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1000:
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprint(n)
}

func shortHome(p string) string {
	if h, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(h, p); err == nil && !strings.HasPrefix(rel, "..") {
			return "~/" + rel
		}
	}
	return p
}
