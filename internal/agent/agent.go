package agent

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/knowledge"
	"github.com/minimagate/waffle/internal/prompt"
	"github.com/minimagate/waffle/internal/tool"
)

type Definition struct {
	Name        string
	Description string
	Model       string
	Effort      string
	Tools       []string
	Disallowed  []string
	Skills      []string
	Context     string
	Body        string
	File        string
}

func parseList(v string) []string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.TrimSuffix(v, "]"), "[")
	var out []string
	for _, p := range strings.Split(v, ",") {
		p = strings.Trim(strings.TrimSpace(p), `"'`)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

var standardModels = map[string][]string{
	"opus": {"strong", config.MainModel}, "sonnet": {config.MainModel}, "haiku": {config.FastModel}, "inherit": {""},
	"maple": {"strong", config.MainModel}, "caramel": {config.MainModel}, "butter": {config.FastModel},
}

func mapModel(name string, aliases map[string]string) string {
	if _, ok := aliases[name]; ok {
		return name
	}
	if picks, ok := standardModels[strings.ToLower(name)]; ok {
		for _, p := range picks {
			if _, ok := aliases[p]; ok || p == "" || p == config.FastModel {
				return p
			}
		}
		return picks[len(picks)-1]
	}
	return name
}

func normalizeTools(xs []string) []string {
	var out []string
	for _, x := range xs {
		out = append(out, tool.FromStandard(x))
	}
	return out
}

func parse(file, repoRoot string) (Definition, error) {
	b, err := config.ReadOwn(file, repoRoot)
	if err != nil {
		return Definition{}, err
	}
	meta, body := knowledge.Frontmatter(string(b))
	d := Definition{
		Name:        meta["name"],
		Description: meta["description"],
		Model:       meta["model"],
		Effort:      meta["effort"],
		Tools:       normalizeTools(parseList(meta["tools"])),
		Disallowed:  normalizeTools(parseList(meta["disallowedTools"])),
		Skills:      parseList(meta["skills"]),
		Context:     meta["context"],
		Body:        strings.TrimSpace(body),
		File:        file,
	}
	if d.Name == "" {
		d.Name = strings.TrimSuffix(filepath.Base(file), ".md")
	}
	if d.Description == "" {
		return d, fmt.Errorf("%s: description is required", file)
	}
	if d.Context == "" {
		d.Context = "fresh"
	}
	if d.Context != "fresh" && d.Context != "fork" {
		return d, fmt.Errorf("%s: context must be fresh or fork", file)
	}
	return d, nil
}

type Catalog struct {
	defs     map[string]Definition
	Warnings []string
}

func Load(home, repoRoot string, aliases map[string]string) *Catalog {
	c := &Catalog{defs: map[string]Definition{}}
	from := map[string]string{}
	dirs := []string{filepath.Join(home, "agents")}
	if dir := config.RepoDir(repoRoot); dir != "" {
		dirs = append(dirs, filepath.Join(dir, "agents"))
	}
	for _, dir := range dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
		for _, f := range files {
			d, err := parse(f, repoRoot)
			if err != nil {
				c.Warnings = append(c.Warnings, err.Error())
				continue
			}
			if strings.EqualFold(d.Name, "waffle") {
				c.Warnings = append(c.Warnings, "agent "+d.Name+" in "+d.File+" ignored: the main agent is built in")
				continue
			}
			d.Model = mapModel(d.Model, aliases)
			if d.Model != "" && d.Model != config.MainModel && d.Model != config.FastModel {
				if _, ok := aliases[d.Model]; !ok && !strings.Contains(d.Model, "/") {
					c.Warnings = append(c.Warnings, fmt.Sprintf("agent %s: model %q is not an alias in [models]; it runs on the current model", d.Name, d.Model))
					d.Model = ""
				}
			}
			key := strings.ToLower(d.Name)
			if prev, ok := from[key]; ok {
				c.Warnings = append(c.Warnings, fmt.Sprintf("agent %s in %s replaces the one in %s", d.Name, f, prev))
			}
			from[key] = f
			c.defs[key] = d
		}
	}
	return c
}

func (c *Catalog) Get(name string) (Definition, bool) {
	name = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "@"))
	if d, ok := c.defs[strings.ToLower(name)]; ok {
		return d, true
	}
	for _, d := range c.List() {
		if strings.EqualFold(d.Name, name) || strings.EqualFold(DisplayName(d.Name), name) {
			return d, true
		}
	}
	return Definition{}, false
}

func (c *Catalog) Names() []string {
	var out []string
	for _, d := range c.List() {
		out = append(out, d.Name)
	}
	return out
}

func (c *Catalog) List() []Definition {
	var out []Definition
	for _, d := range c.defs {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func DisplayName(name string) string {
	r := []rune(strings.NewReplacer("-", " ", "_", " ").Replace(name))
	if len(r) == 0 {
		return name
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

func (d Definition) ModelName() string {
	if d.Model == "" {
		return config.MainModel
	}
	return d.Model
}

func (d Definition) Prompt(k *knowledge.Knowledge) string {
	var sb strings.Builder
	sb.WriteString(d.Body)
	for _, s := range d.Skills {
		if body := k.Body(s); body != "" {
			sb.WriteString("\n\n" + body)
		}
	}
	if r := k.RepoInstructions(); r != "" {
		sb.WriteString("\n" + strings.TrimRight(r, "\n"))
	}
	sb.WriteString("\n\n" + prompt.Subagent)
	return sb.String()
}

func Context(k *knowledge.Knowledge, cwd, scratch string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "<waffle>\nWorking directory: %s, in the repository at %s. Use paths relative to it or absolute paths.\n%s\n", cwd, k.Repo.Root, knowledge.Today())
	if scratch != "" {
		fmt.Fprintf(&sb, "Scratchpad: %s, shared with the main agent. Write there freely to try code or keep long output, instead of /tmp or the repository.\n", scratch)
	}
	sb.WriteString("</waffle>")
	return sb.String()
}

func ForkTask(task string) string {
	return "<fork>\n" + prompt.Fork + "\n</fork>\n\n" + task
}
