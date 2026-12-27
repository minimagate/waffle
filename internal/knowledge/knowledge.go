package knowledge

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/prompt"
	"github.com/minimagate/waffle/internal/tool"
	"github.com/minimagate/waffle/internal/worktree"
)

type Skill struct {
	Name        string
	Description string
	Dir         string
	File        string
	Scope       string
}

type Repo struct {
	Name   string
	Root   string
	Main   string
	Git    bool
	Branch string
	Remote string
}

func DetectRepo(cwd string) Repo {
	r := Repo{Name: filepath.Base(cwd), Root: cwd}
	c, ok := worktree.Locate(cwd)
	if !ok {
		return r
	}
	r.Git, r.Root, r.Main, r.Branch = true, c.Root, c.Main, c.Branch
	r.Name = filepath.Base(c.Main)
	if u, err := exec.Command("git", "-C", cwd, "remote", "get-url", "origin").Output(); err == nil {
		r.Remote = strings.TrimSpace(string(u))
	}
	return r
}

func (r Repo) TrustName() string {
	where := r.Main
	if where == "" {
		where = r.Root
	}
	if real, err := filepath.EvalSymlinks(where); err == nil {
		where = real
	}
	sum := sha256.Sum256([]byte(where))
	return r.Name + "-" + hex.EncodeToString(sum[:4])
}

func (r Repo) Checkout() string {
	if !r.Git || holdsWaffle(r.Root) {
		return ""
	}
	return r.Root
}

func (r Repo) MainCheckout() string {
	if !r.Git || holdsWaffle(r.Main) {
		return ""
	}
	return r.Main
}

func holdsWaffle(root string) bool {
	return filepath.Clean(config.RepoDir(root)) == filepath.Clean(config.Dir())
}

type Doc struct {
	File string
	Text string
}

func (k *Knowledge) RepoInstructions() string {
	if k.RepoDoc.Text == "" {
		return ""
	}
	return fmt.Sprintf("\n<instructions scope=\"repository\" file=%q>\n%s\n</instructions>\n", k.RepoDoc.File, k.RepoDoc.Text)
}

type Knowledge struct {
	Repo     Repo
	System   string
	Global   Doc
	RepoDoc  Doc
	skills   map[string]Skill
	commands map[string]Command
	Warnings []string
}

var instructionFiles = []string{"WAFFLE.md", "AGENTS.md", "CLAUDE.md"}

func readDoc(dir string, names []string, repo string) Doc {
	if dir == "" {
		return Doc{}
	}
	for _, name := range names {
		if b, err := config.ReadOwn(filepath.Join(dir, name), repo); err == nil {
			return Doc{File: name, Text: strings.TrimSpace(string(b))}
		}
	}
	return Doc{}
}

func Frontmatter(text string) (map[string]string, string) {
	meta := map[string]string{}
	firstEnd := strings.IndexByte(text, '\n')
	if firstEnd < 0 {
		return meta, text
	}
	if strings.TrimRight(text[:firstEnd], " \t\r") != "---" {
		return meta, text
	}
	pos := firstEnd + 1
	closeStart, closeEnd := -1, -1
	for pos <= len(text) {
		nl := strings.IndexByte(text[pos:], '\n')
		var line string
		var next int
		if nl < 0 {
			line = text[pos:]
			next = len(text)
		} else {
			line = text[pos : pos+nl]
			next = pos + nl + 1
		}
		if strings.TrimRight(line, " \t\r") == "---" {
			closeStart, closeEnd = pos, next
			break
		}
		if nl < 0 {
			break
		}
		pos = next
	}
	if closeStart < 0 {
		return meta, text
	}
	head := text[firstEnd+1 : closeStart]
	body := text[closeEnd:]
	var key string
	isList := false
	sc := bufio.NewScanner(strings.NewReader(head))
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		trimmed := strings.TrimSpace(line)
		if item, ok := listItem(trimmed); ok && key != "" && (isList || meta[key] == "") {
			isList = true
			if meta[key] == "" {
				meta[key] = item
			} else {
				meta[key] += ", " + item
			}
			continue
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if key != "" && trimmed != "" {
				meta[key] = strings.TrimSpace(meta[key] + " " + trimmed)
			}
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(k)
		isList = false
		v = strings.TrimSpace(v)
		if v == ">" || v == "|" || v == ">-" || v == "|-" {
			v = ""
		}
		meta[key] = unquote(v)
	}
	return meta, body
}

func listItem(trimmed string) (string, bool) {
	if trimmed == "-" {
		return "", false
	}
	if v, ok := strings.CutPrefix(trimmed, "- "); ok {
		return unquote(strings.TrimSpace(v)), true
	}
	return "", false
}

func unquote(v string) string {
	if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
		return v[1 : len(v)-1]
	}
	return v
}

func readSkill(file, scope, repo string) (Skill, bool) {
	b, err := config.ReadOwn(file, repo)
	if err != nil {
		return Skill{}, false
	}
	meta, _ := Frontmatter(string(b))
	name := meta["name"]
	if name == "" {
		name = filepath.Base(filepath.Dir(file))
	}
	return Skill{Name: name, Description: meta["description"], Dir: filepath.Dir(file), File: file, Scope: scope}, true
}

func scan(dir, scope, repo string, out *[]Skill) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		file := filepath.Join(dir, e.Name(), "SKILL.md")
		if info, err := os.Stat(file); err != nil || info.IsDir() {
			continue
		}
		if s, ok := readSkill(file, scope, repo); ok {
			*out = append(*out, s)
		}
	}
}

func Load(root string, repo Repo) *Knowledge {
	k := &Knowledge{Repo: repo, skills: map[string]Skill{}, commands: loadCommands(root, repo.Checkout())}
	k.Global = readDoc(root, instructionFiles[:2], repo.Checkout())
	k.System = readDoc(root, []string{"SYSTEM.md"}, repo.Checkout()).Text
	k.RepoDoc = readDoc(repo.Checkout(), instructionFiles, repo.Checkout())
	var found []Skill
	if root != "" {
		scan(filepath.Join(root, "skills"), "global", repo.Checkout(), &found)
	}
	if dir := config.RepoDir(repo.Checkout()); dir != "" {
		scan(filepath.Join(dir, "skills"), "repo", repo.Checkout(), &found)
	}
	for _, s := range found {
		prev, ok := k.skills[s.Name]
		if !ok {
			k.skills[s.Name] = s
			continue
		}
		winner, loser := prev, s
		if s.Scope == "repo" && prev.Scope != "repo" {
			winner, loser = s, prev
		}
		k.skills[s.Name] = winner
		k.Warnings = append(k.Warnings, fmt.Sprintf("skill %q in %s shadows the one in %s", s.Name, winner.Dir, loser.Dir))
	}
	return k
}

func (k *Knowledge) Skills() []Skill {
	var out []Skill
	for _, s := range k.skills {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (k *Knowledge) All() []tool.SkillInfo {
	var out []tool.SkillInfo
	for _, s := range k.Skills() {
		out = append(out, tool.SkillInfo{Name: s.Name, Description: s.Description})
	}
	return out
}

func (k *Knowledge) Load(name string) (string, string, error) {
	s, ok := k.skills[name]
	if !ok {
		for n, sk := range k.skills {
			if strings.EqualFold(n, name) {
				s, ok = sk, true
				break
			}
		}
	}
	if !ok {
		return "", "", fmt.Errorf("no skill named %q; skill_list shows them all", name)
	}
	b, err := config.ReadOwn(s.File, k.Repo.Checkout())
	if err != nil {
		return "", "", err
	}
	_, body := Frontmatter(string(b))
	return strings.TrimSpace(body), s.Dir, nil
}

func (k *Knowledge) Body(name string) string {
	body, dir, err := k.Load(name)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("<skill name=%q folder=%q>\n%s\n</skill>", name, dir, body)
}

type Setting struct {
	Cwd      string
	Scratch  string
	Agents   []string
	Memory   string
	Hooks    string
	Sessions string
}

func (k *Knowledge) MainPrompt(st Setting) string {
	cwd, agents := st.Cwd, st.Agents
	var sb strings.Builder
	if k.System != "" {
		sb.WriteString(k.System)
	} else {
		sb.WriteString(prompt.Waffle)
	}
	sb.WriteString("\n\n")
	fmt.Fprintf(&sb, "<environment>\nworking directory: %s\nrepository: %s (root %s)\n", cwd, k.Repo.Name, k.Repo.Root)
	if k.Repo.Git {
		fmt.Fprintf(&sb, "git: yes, branch at start %s\n", k.Repo.Branch)
	} else {
		sb.WriteString("git: no\n")
	}
	fmt.Fprintf(&sb, "platform: %s\n%s\n", platform(), Today())
	sb.WriteString("</environment>\n")
	if k.Global.Text != "" {
		sb.WriteString("\n<instructions scope=\"global\">\n" + k.Global.Text + "\n</instructions>\n")
	}
	if listed := k.Skills(); len(listed) > 0 {
		sb.WriteString("\n<skills>\n" + prompt.SkillsIntro + "\n\n")
		for _, s := range listed {
			fmt.Fprintf(&sb, "- %s: %s\n", s.Name, s.Description)
		}
		sb.WriteString("</skills>\n")
	}
	if len(agents) > 0 {
		first, _, _ := strings.Cut(agents[0], ":")
		first = strings.TrimSpace(first)
		label := displayAgent(first)
		fmt.Fprintf(&sb, "\n<agents>\n"+prompt.Agents+"\n\nThe agents, by the name you pass:\n", first, label)
		for _, a := range agents {
			sb.WriteString("- " + a + "\n")
		}
		sb.WriteString("</agents>\n")
	}
	sb.WriteString(k.RepoInstructions())
	return sb.String()
}

func SessionContext(st Setting) string {
	var sb strings.Builder
	if st.Scratch != "" {
		fmt.Fprintf(&sb, "\n<scratchpad>\n%s\n%s\n</scratchpad>\n", st.Scratch, prompt.Scratchpad)
	}
	if st.Sessions != "" {
		sb.WriteString("\n<sessions>\n" + prompt.Sessions + "\n\nWhen you started:\n" + st.Sessions + "\n</sessions>\n")
	}
	sb.WriteString(st.Memory)
	if st.Hooks != "" {
		sb.WriteString("\n<hook_context>\nFrom the user's SessionStart hooks:\n" + st.Hooks + "\n</hook_context>\n")
	}
	if sb.Len() == 0 {
		return ""
	}
	return "<waffle>\n" + prompt.SessionContext + "\n" + sb.String() + "</waffle>"
}

func displayAgent(name string) string {
	s := strings.NewReplacer("-", " ", "_", " ").Replace(name)
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

func Today() string {
	now := time.Now()
	zone, _ := now.Zone()
	return fmt.Sprintf("date: %s (%s). This is the real current date; your training data may be older, so trust it for anything time-related.", now.Format("Monday, 2 January 2006"), zone)
}

func platform() string {
	out, err := exec.Command("uname", "-sm").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}
