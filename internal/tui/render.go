package tui

import (
	"fmt"
	"image/color"
	"reflect"
	"regexp"
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/styles"
	"charm.land/lipgloss/v2"
	"github.com/michelangelogubinelli/waffle/internal/client"
	"github.com/michelangelogubinelli/waffle/internal/delight"
)

type theme struct {
	dark  bool
	text  lipgloss.Style
	dim   lipgloss.Style
	faint lipgloss.Style
	bold  lipgloss.Style
	ok    lipgloss.Style
	bad   lipgloss.Style
	add   lipgloss.Style
	del   lipgloss.Style
	boxBg color.Color
	tier  map[string]lipgloss.Style
	plan  lipgloss.Style
	auto  lipgloss.Style
}

func newTheme(dark bool) theme {
	ld := lipgloss.LightDark(dark)
	t := theme{dark: dark}
	t.text = lipgloss.NewStyle()
	t.dim = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#6b6b6b"), lipgloss.Color("#999999")))
	t.faint = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#9e9e9e"), lipgloss.Color("#666666")))
	t.bold = lipgloss.NewStyle().Bold(true)
	t.ok = t.text
	t.bad = lipgloss.NewStyle().Bold(true)
	t.add = lipgloss.NewStyle().Background(ld(lipgloss.Color("#ececec"), lipgloss.Color("#303030")))
	t.del = t.faint
	t.boxBg = ld(lipgloss.Color("#f0f0f0"), lipgloss.Color("#2b2b2b"))
	t.tier = map[string]lipgloss.Style{}
	t.plan = t.bold
	t.auto = lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#2f6fb3"), lipgloss.Color("#6ea8e6")))
	return t
}

func (t theme) tierStyle(name string) lipgloss.Style { return t.text }

type markdown struct {
	width int
	dark  bool
	r     *glamour.TermRenderer
}

func (md *markdown) render(text string, width int, dark bool) string {
	if md.r == nil || md.width != width || md.dark != dark {
		cfg := styles.DarkStyleConfig
		if !dark {
			cfg = styles.LightStyleConfig
		}
		neutral(reflect.ValueOf(&cfg).Elem())
		zero := uint(0)
		cfg.Document.Margin = &zero
		cfg.Document.BlockPrefix = ""
		cfg.Document.BlockSuffix = ""
		code := "245"
		if !dark {
			code = "240"
		}
		cfg.Code.Prefix = ""
		cfg.Code.Suffix = ""
		cfg.Code.Color = &code
		cfg.CodeBlock.Color = &code
		cfg.CodeBlock.Chroma = nil
		cfg.CodeBlock.Theme = ""
		cfg.H1.Prefix = "# "
		cfg.H1.Suffix = ""
		r, err := glamour.NewTermRenderer(glamour.WithStyles(cfg), glamour.WithWordWrap(width))
		if err != nil {
			return text
		}
		md.r, md.width, md.dark = r, width, dark
	}
	out, err := md.r.Render(text)
	if err != nil {
		return text
	}
	lines := strings.Split(strings.Trim(out, "\n"), "\n")
	for i, l := range lines {
		lines[i] = trailing.ReplaceAllString(l, "\x1b[0m")
	}
	return strings.Join(lines, "\n")
}

var trailing = regexp.MustCompile(`( |\x1b\[[0-9;]*m)+$`)

func neutral(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			neutral(v.Elem())
		}
	case reflect.Struct:
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			if !f.CanSet() {
				continue
			}
			name := t.Field(i).Name
			if (name == "Color" || name == "BackgroundColor") && f.Kind() == reflect.Pointer {
				f.Set(reflect.Zero(f.Type()))
				continue
			}
			neutral(f)
		}
	}
}

func uintPtr(u uint) *uint { return &u }

func indent(s, first, rest string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		if i == 0 {
			lines[i] = first + lines[i]
		} else {
			lines[i] = rest + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}

func collapse(s string, n int) (string, int) {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) <= n {
		return strings.Join(lines, "\n"), 0
	}
	return strings.Join(lines[:n], "\n"), len(lines) - n
}

func clip(s string, w int) string {
	if w <= 1 {
		return ""
	}
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	return string(r[:w-1]) + "…"
}

func (m *model) shaded(lines []string) string {
	w := max(20, m.width)
	bg := lipgloss.NewStyle().Background(m.th.boxBg)
	out := make([]string, len(lines))
	for i, l := range lines {
		pad := max(0, w-lipgloss.Width(l))
		out[i] = bg.Render(l + strings.Repeat(" ", pad))
	}
	return strings.Join(out, "\n")
}

func wrapPlain(text string, width int) []string {
	var out []string
	for _, para := range strings.Split(text, "\n") {
		wrapped := lipgloss.Wrap(para, max(10, width), "")
		out = append(out, strings.Split(wrapped, "\n")...)
	}
	return out
}

func (m *model) renderUser(text string) string {
	var lines []string
	for _, l := range wrapPlain(text, max(20, m.width)-4) {
		lines = append(lines, "  "+l)
	}
	return m.shaded(lines)
}

func (m *model) renderAssistant(text, agent string) string {
	body := m.md.render(text, max(20, m.width-2), m.th.dark)
	return indent(body, "⏺ ", "  ")
}

var toolTitles = map[string]string{
	"read": "Read", "glob": "Glob", "grep": "Grep", "write": "Write", "edit": "Update", "bash": "Bash",
	"skill_list": "Skills", "skill_load": "Skill", "web_search": "Search", "web_fetch": "Fetch", "agent": "Agent",
}

func toolTitle(name string) string {
	if t, ok := toolTitles[name]; ok {
		return t
	}
	return name
}

func (m *model) callLine(bullet string, call *client.Call, suffix ...string) string {
	title := toolTitle(call.Name)
	tail := strings.Join(suffix, "")
	args := clip(client.Summary(call.Name, call.Args), max(10, m.width-len(title)-6-len([]rune(tail))))
	line := bullet + " " + m.th.bold.Render(title) + m.th.dim.Render("("+args+")")
	if tail != "" {
		line += m.th.faint.Render(tail)
	}
	return line
}

func (m *model) renderTool(call *client.Call, res *client.Result) string {
	bullet := "⏺"
	if res.IsError {
		bullet = m.th.bad.Render("✗")
	}
	var suffix string
	switch res.By {
	case "judge", "judge+":
		suffix = "  · judged"
	case "trust":
		suffix = "  · trusted"
	case "you", "you, always":
		suffix = "  · allowed by you"
	}
	head := m.callLine(bullet, call, suffix)
	var body string
	switch {
	case res.Diff != "":
		adds, dels := 0, 0
		for _, l := range strings.Split(res.Diff, "\n") {
			if strings.HasPrefix(l, "+") {
				adds++
			} else if strings.HasPrefix(l, "-") {
				dels++
			}
		}
		body = m.th.dim.Render(fmt.Sprintf("%d added, %d removed", adds, dels)) + "\n" + m.renderDiff(res.Diff)
	case !res.IsError && (call.Name == "read" || call.Name == "skill_load" || call.Name == "glob" || call.Name == "grep" || call.Name == "skill_list"):
		n := strings.Count(strings.TrimRight(res.Content, "\n"), "\n") + 1
		unit := "lines"
		if call.Name == "glob" {
			unit = "files"
		}
		if strings.HasPrefix(res.Content, "No ") {
			body = m.th.dim.Render(firstLine(res.Content))
		} else {
			body = m.th.dim.Render(fmt.Sprintf("%d %s", n, unit))
		}
	default:
		out, more := collapse(res.Content, 3)
		var lines []string
		for _, l := range strings.Split(out, "\n") {
			lines = append(lines, m.th.dim.Render(clip(l, m.width-6)))
		}
		body = strings.Join(lines, "\n")
		if more > 0 {
			body += "\n" + m.th.faint.Render(fmt.Sprintf("… +%d lines (ctrl+o to expand)", more))
		}
	}
	if strings.TrimSpace(stripANSI(body)) == "" {
		return head
	}
	return head + "\n" + indent(body, "  ⎿  ", "     ")
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}

func (m *model) renderDiff(diff string) string {
	lines := strings.Split(strings.TrimRight(diff, "\n"), "\n")
	more := 0
	if len(lines) > 24 {
		more = len(lines) - 24
		lines = lines[:24]
	}
	w := max(20, m.width-6)
	var out []string
	for _, l := range lines {
		if l == "" {
			continue
		}
		kind := l[0]
		num, text, _ := strings.Cut(l[1:], "\t")
		text = strings.ReplaceAll(text, "\t", "    ")
		row := fmt.Sprintf("%4s %c %s", num, kind, text)
		row = clip(row, w)
		pad := strings.Repeat(" ", max(0, w-lipgloss.Width(row)))
		switch kind {
		case '+':
			out = append(out, m.th.add.Render(row+pad))
		case '-':
			out = append(out, m.th.del.Render(row))
		default:
			out = append(out, m.th.faint.Render(row))
		}
	}
	s := strings.Join(out, "\n")
	if more > 0 {
		s += "\n" + m.th.faint.Render(fmt.Sprintf("… +%d lines (ctrl+o to expand)", more))
	}
	return s
}

func (m *model) renderBlocked(call *client.Call, reason string) string {
	head := m.callLine(m.th.bad.Render("⊘"), call)
	body := lipgloss.NewStyle().Width(max(20, m.width-6)).Render("Blocked: " + reason)
	keys := m.th.faint.Render("ctrl+y allow once · ctrl+t always for this repo")
	return head + "\n" + indent(m.th.dim.Render(body)+"\n"+keys, "  ⎿  ", "     ")
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (m *model) header() string {
	sprite := delight.Waffle3D(m.moment.Variant(m.frame)).Lines()
	repo := m.eng.Repo()
	where := shortHome(m.opt.Cwd)
	if repo.Branch != "" {
		where += " · " + repo.Branch
	}
	effort := m.eng.Model().Effort
	info := []string{
		m.th.bold.Render("waffle") + " " + m.th.faint.Render("v"+m.opt.Version),
		m.th.dim.Render(titleCase(m.tierName()) + ifs(effort != "", " · "+effort+" effort", "")),
		m.th.dim.Render(where),
		m.th.faint.Render(m.greeting),
	}
	if m.width < 60 {
		return strings.Join(info, "\n")
	}
	var lines []string
	for i := 0; i < max(len(sprite), len(info)); i++ {
		l := strings.Repeat(" ", 16)
		if i < len(sprite) {
			l = sprite[i]
		}
		if i < len(info) {
			l += "   " + info[i]
		}
		lines = append(lines, l)
	}
	return strings.Join(lines, "\n")
}

func ifs(c bool, a, b string) string {
	if c {
		return a
	}
	return b
}

func stripANSI(s string) string {
	var sb strings.Builder
	esc := false
	for _, r := range s {
		if r == '\x1b' {
			esc = true
			continue
		}
		if esc {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				esc = false
			}
			continue
		}
		sb.WriteRune(r)
	}
	return sb.String()
}
