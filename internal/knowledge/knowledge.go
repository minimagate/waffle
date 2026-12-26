package knowledge

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/minimagate/waffle/internal/prompt"
	"github.com/minimagate/waffle/internal/tool"
)

type Skill struct {
	Name        string
	Description string
	Dir         string
	File        string
	Scope       string
	Listed      bool
}

type Repo struct {
	Name   string
	Root   string
	Git    bool
	Branch string
	Remote string
}

func DetectRepo(cwd string) Repo {
	r := Repo{Name: filepath.Base(cwd), Root: cwd}
	top, err := exec.Command("git", "-C", cwd, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return r
	}
	r.Git = true
	r.Root = strings.TrimSpace(string(top))
	r.Name = filepath.Base(r.Root)
	if common, err := exec.Command("git", "-C", cwd, "rev-parse", "--path-format=absolute", "--git-common-dir").Output(); err == nil {
		c := strings.TrimSpace(string(common))
		if filepath.Base(c) == ".git" {
			r.Name = filepath.Base(filepath.Dir(c))
		}
	}
	if b, err := exec.Command("git", "-C", cwd, "branch", "--show-current").Output(); err == nil {
		r.Branch = strings.TrimSpace(string(b))
	}
	if u, err := exec.Command("git", "-C", cwd, "remote", "get-url", "origin").Output(); err == nil {
		r.Remote = strings.TrimSpace(string(u))
	}
	return r
}

type Doc struct {
	File string
	Text string
}

func RepoDir(root, repoRoot string) string {
	if repoRoot == "" {
		return ""
	}
	dir := filepath.Join(repoRoot, ".waffle")
	a, errA := os.Stat(dir)
	b, errB := os.Stat(root)
	if errA == nil && errB == nil && os.SameFile(a, b) {
		return ""
	}
	return dir
}

func (k *Knowledge) RepoInstructions() string {
	var sb strings.Builder
	for _, d := range k.RepoDocs {
		if d.Text != "" {
			fmt.Fprintf(&sb, "\n<instructions scope=\"repository\" file=%q>\n%s\n</instructions>\n", d.File, d.Text)
		}
	}
	return sb.String()
}

type Knowledge struct {
	Root     string
	Repo     Repo
	Global   string
	RepoDocs []Doc
	skills   map[string]Skill
	commands map[string]Command
	Warnings []string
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

func readSkill(file, scope string, listed bool) (Skill, bool) {
	b, err := os.ReadFile(file)
	if err != nil {
		return Skill{}, false
	}
	meta, _ := Frontmatter(string(b))
	name := meta["name"]
	if name == "" {
		name = filepath.Base(filepath.Dir(file))
	}
	return Skill{Name: name, Description: meta["description"], Dir: filepath.Dir(file), File: file, Scope: scope, Listed: listed}, true
}

func scan(dir, scope string, listed bool, out *[]Skill) {
	walk(dir, scope, listed, out, map[string]bool{})
}

func walk(dir, scope string, listed bool, out *[]Skill, seen map[string]bool) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil || seen[real] {
		return
	}
	seen[real] = true
	_ = filepath.WalkDir(real, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.Type()&fs.ModeSymlink != 0 {
			if info, err := os.Stat(p); err == nil && info.IsDir() {
				walk(p, scope, listed, out, seen)
				return nil
			}
		}
		if !d.IsDir() && d.Name() == "SKILL.md" {
			if s, ok := readSkill(p, scope, listed); ok {
				*out = append(*out, s)
			}
		}
		return nil
	})
}

var rank = map[string]int{"project": 0, "repo": 1, "core": 2, "category": 3}

func Load(root string, repo Repo) *Knowledge {
	k := &Knowledge{Root: root, Repo: repo, skills: map[string]Skill{}, commands: loadCommands(root, repo.Root)}
	if root != "" {
		if b, err := os.ReadFile(filepath.Join(root, "WAFFLE.md")); err == nil {
			k.Global = strings.TrimSpace(string(b))
		}
	}
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		if b, err := os.ReadFile(filepath.Join(repo.Root, name)); err == nil {
			k.RepoDocs = append(k.RepoDocs, Doc{File: name, Text: strings.TrimSpace(string(b))})
			break
		}
	}
	if b, err := os.ReadFile(filepath.Join(repo.Root, "WAFFLE.md")); err == nil {
		k.RepoDocs = append(k.RepoDocs, Doc{File: "WAFFLE.md", Text: strings.TrimSpace(string(b))})
	}
	var found []Skill
	if root != "" {
		if ents, err := os.ReadDir(root); err == nil {
			for _, e := range ents {
				if strings.HasPrefix(e.Name(), ".") {
					continue
				}
				info, err := os.Stat(filepath.Join(root, e.Name()))
				if err != nil || !info.IsDir() {
					continue
				}
				switch e.Name() {
				case "core", "skills":
					scan(filepath.Join(root, e.Name()), "core", true, &found)
				case "projects":
					scan(filepath.Join(root, "projects", repo.Name), "project", true, &found)
				case "agents", "commands":
				default:
					scan(filepath.Join(root, e.Name()), "category", false, &found)
				}
			}
		}
	}
	if dir := RepoDir(root, repo.Root); dir != "" {
		scan(filepath.Join(dir, "skills"), "repo", true, &found)
	}
	for _, s := range found {
		prev, ok := k.skills[s.Name]
		if !ok {
			k.skills[s.Name] = s
			continue
		}
		winner, loser := prev, s
		if rank[s.Scope] < rank[prev.Scope] {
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
	sort.Slice(out, func(i, j int) bool {
		if out[i].Listed != out[j].Listed {
			return out[i].Listed
		}
		return out[i].Name < out[j].Name
	})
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
	b, err := os.ReadFile(s.File)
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
	Cwd     string
	Scratch string
	Agents  []string
	Memory  string
	Hooks   string
}

func (k *Knowledge) MainPrompt(st Setting) string {
	cwd, agents := st.Cwd, st.Agents
	var sb strings.Builder
	sb.WriteString(prompt.Waffle)
	sb.WriteString("\n\n")
	fmt.Fprintf(&sb, "<environment>\nworking directory: %s\nrepository: %s (root %s)\n", cwd, k.Repo.Name, k.Repo.Root)
	if k.Repo.Git {
		fmt.Fprintf(&sb, "git: yes, branch at start %s\n", k.Repo.Branch)
	} else {
		sb.WriteString("git: no\n")
	}
	fmt.Fprintf(&sb, "platform: %s\n%s\n", platform(), Today())
	if st.Scratch != "" {
		fmt.Fprintf(&sb, "scratchpad: %s\n", st.Scratch)
	}
	sb.WriteString("</environment>\n")
	if st.Scratch != "" {
		sb.WriteString("\n" + prompt.Scratchpad + "\n")
	}
	if k.Global != "" {
		sb.WriteString("\n<instructions scope=\"global\">\n" + k.Global + "\n</instructions>\n")
	}
	var listed []Skill
	var others []string
	for _, s := range k.Skills() {
		if s.Listed {
			listed = append(listed, s)
		} else {
			others = append(others, s.Name)
		}
	}
	if len(listed) > 0 {
		sb.WriteString("\n<skills>\nBefore work that matches a skill's description, load it with skill_load and follow it; look again when the work changes.\n")
		for _, s := range listed {
			fmt.Fprintf(&sb, "- %s: %s\n", s.Name, s.Description)
		}
		sb.WriteString("</skills>\n")
	}
	if len(others) > 0 {
		names := others
		more := ""
		if len(names) > 60 {
			more = fmt.Sprintf(" and %d more", len(names)-60)
			names = names[:60]
		}
		fmt.Fprintf(&sb, "\nMore skills, not described here: %s%s. When a task matches one by name, or is not plain coding, load it with skill_load (skill_list shows descriptions) before you start.\n", strings.Join(names, ", "), more)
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
	sb.WriteString(st.Memory)
	if st.Hooks != "" {
		sb.WriteString("\n<hook_context>\nFrom the user's session_start hooks:\n" + st.Hooks + "\n</hook_context>\n")
	}
	return sb.String()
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
