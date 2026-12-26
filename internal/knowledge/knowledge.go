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

	"github.com/michelangelogubinelli/waffle/internal/tool"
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

type Knowledge struct {
	Root     string
	Repo     Repo
	Global   string
	RepoDoc  string
	RepoFile string
	skills   map[string]Skill
	Warnings []string
}

func Frontmatter(text string) (map[string]string, string) {
	meta := map[string]string{}
	if !strings.HasPrefix(text, "---\n") && !strings.HasPrefix(text, "---\r\n") {
		return meta, text
	}
	rest := text[strings.Index(text, "\n")+1:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return meta, text
	}
	head := rest[:end]
	body := rest[end+4:]
	body = strings.TrimPrefix(strings.TrimPrefix(body, "\r"), "\n")
	var key string
	sc := bufio.NewScanner(strings.NewReader(head))
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if key != "" {
				meta[key] = strings.TrimSpace(meta[key] + " " + strings.TrimSpace(line))
			}
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if v == ">" || v == "|" || v == ">-" || v == "|-" {
			v = ""
		}
		meta[key] = strings.Trim(v, `"'`)
	}
	return meta, body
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
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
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
	k := &Knowledge{Root: root, Repo: repo, skills: map[string]Skill{}}
	if root != "" {
		if b, err := os.ReadFile(filepath.Join(root, "WAFFLE.md")); err == nil {
			k.Global = strings.TrimSpace(string(b))
		}
	}
	for _, name := range []string{"WAFFLE.md", "AGENTS.md", "CLAUDE.md"} {
		if b, err := os.ReadFile(filepath.Join(repo.Root, name)); err == nil {
			k.RepoDoc = strings.TrimSpace(string(b))
			k.RepoFile = name
			break
		}
	}
	var found []Skill
	if root != "" {
		if ents, err := os.ReadDir(root); err == nil {
			for _, e := range ents {
				if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
					continue
				}
				switch e.Name() {
				case "core":
					scan(filepath.Join(root, "core"), "core", true, &found)
				case "projects":
					scan(filepath.Join(root, "projects", repo.Name), "project", true, &found)
				case "agents":
				default:
					scan(filepath.Join(root, e.Name()), "category", false, &found)
				}
			}
		}
	}
	scan(filepath.Join(repo.Root, ".waffle", "skills"), "repo", true, &found)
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
		out = append(out, tool.SkillInfo{Name: s.Name, Description: s.Description, Dir: s.Dir})
	}
	return out
}

func (k *Knowledge) Load(name string) (string, string, error) {
	s, ok := k.skills[name]
	if !ok {
		for n, sk := range k.skills {
			if strings.EqualFold(n, name) {
				s, ok = sk, true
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

const base = `You are waffle, a coding agent working in the user's terminal. You read, change and run code with your tools until the task is done, then answer briefly.

- Work in small verified steps: read before you edit, run the narrowest check after each change, and read real output.
- Prefer the read, grep, glob and edit tools over shell equivalents. Use edit for changes to existing files and write only for new files or full rewrites.
- Run independent read-only tools in parallel in one reply.
- Waffle runs in auto mode: there are no permission prompts. A guard checks every action against what the user asked. When the guard blocks a call, its reason comes back as the tool result: do not try to reach the same result another way; choose a safer path, or stop and tell the user what you need.
- Never invent results. If something failed or was not checked, say so.
- Answer in plain markdown, short and direct. Reference code as path:line.`

func (k *Knowledge) MainPrompt(cwd string, toolNames []string, agents []string) string {
	var sb strings.Builder
	sb.WriteString(base)
	sb.WriteString("\n\n")
	fmt.Fprintf(&sb, "<environment>\nworking directory: %s\nrepository: %s (root %s)\n", cwd, k.Repo.Name, k.Repo.Root)
	if k.Repo.Git {
		fmt.Fprintf(&sb, "git: yes, branch at start %s\n", k.Repo.Branch)
	} else {
		sb.WriteString("git: no\n")
	}
	fmt.Fprintf(&sb, "platform: %s\n</environment>\n", platform())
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
		sb.WriteString("\n<skills>\nLoad a skill with skill_load before work that matches its description.\n")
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
		sb.WriteString("\n<agents>\nCall one with the agent tool when its description fits; give it a self-contained task.\n")
		for _, a := range agents {
			sb.WriteString("- " + a + "\n")
		}
		sb.WriteString("</agents>\n")
	}
	if k.RepoDoc != "" {
		fmt.Fprintf(&sb, "\n<instructions scope=\"repository\" file=%q>\n%s\n</instructions>\n", k.RepoFile, k.RepoDoc)
	}
	return sb.String()
}

func platform() string {
	out, err := exec.Command("uname", "-sm").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}
