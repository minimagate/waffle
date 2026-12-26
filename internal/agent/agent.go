package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/michelangelogubinelli/waffle/internal/knowledge"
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

const DefaultModel = "caramel"

var builtin = []Definition{
	{
		Name:        "advisor",
		Description: "Second opinion on hard problems, plans and reviews. Reads the code, never changes it.",
		Model:       "maple",
		Effort:      "high",
		Tools:       []string{"read", "glob", "grep", "web_search", "web_fetch", "skill_list", "skill_load"},
		Context:     "fresh",
		Body: `You are a senior engineer giving a second opinion. You never change anything.

1. Read the code and evidence the task points to before you answer.
2. Answer what was asked. For a plan or an architecture: the problem, the shape of the solution, the slices in order, the risks and how each is checked.
3. For each open decision: one recommendation, its two best reasons, and what would change your mind.
4. Name any risk or wrong assumption the task missed.

Be concrete: paths, names, numbers. No preamble.`,
	},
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

var modelAliases = map[string]string{"opus": "maple", "sonnet": "caramel", "haiku": "butter", "inherit": ""}

var toolAliases = map[string]string{"Read": "read", "Grep": "grep", "Glob": "glob", "Bash": "bash", "Edit": "edit", "Write": "write", "WebFetch": "web_fetch", "WebSearch": "web_search", "Agent": "agent"}

func normalizeTools(xs []string) []string {
	var out []string
	for _, x := range xs {
		if a, ok := toolAliases[x]; ok {
			x = a
		}
		out = append(out, x)
	}
	return out
}

func Parse(file string) (Definition, error) {
	b, err := os.ReadFile(file)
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

func Load(skillsRoot, repoRoot string, tiers map[string]string) *Catalog {
	c := &Catalog{defs: map[string]Definition{}}
	for _, d := range builtin {
		c.defs[d.Name] = d
	}
	from := map[string]string{}
	for _, dir := range []string{filepath.Join(skillsRoot, "agents"), filepath.Join(repoRoot, ".waffle", "agents")} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
		for _, f := range files {
			d, err := Parse(f)
			if err != nil {
				c.Warnings = append(c.Warnings, err.Error())
				continue
			}
			if t, ok := modelAliases[d.Model]; ok {
				d.Model = t
			}
			if d.Model != "" {
				if _, ok := tiers[d.Model]; !ok && !strings.Contains(d.Model, "/") {
					c.Warnings = append(c.Warnings, fmt.Sprintf("agent %s: model %q is not a tier; using %s", d.Name, d.Model, DefaultModel))
					d.Model = ""
				}
			}
			if prev, ok := from[d.Name]; ok {
				c.Warnings = append(c.Warnings, fmt.Sprintf("agent %s in %s replaces the one in %s", d.Name, f, prev))
			}
			from[d.Name] = f
			c.defs[d.Name] = d
		}
	}
	if d, ok := c.defs["waffle"]; ok {
		c.Warnings = append(c.Warnings, "agent waffle in "+d.File+" ignored: the main agent is built in")
		delete(c.defs, "waffle")
	}
	return c
}

func (c *Catalog) Get(name string) (Definition, bool) {
	name = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "@"))
	if d, ok := c.defs[name]; ok {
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
		return DefaultModel
	}
	return d.Model
}

func (d Definition) Prompt(k *knowledge.Knowledge, cwd, scratch string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Working directory: %s, in the repository at %s. Use paths relative to it or absolute paths.\n%s\n", cwd, k.Repo.Root, knowledge.Today())
	if scratch != "" {
		fmt.Fprintf(&sb, "Scratchpad: %s, shared with the main agent. Write there freely to try code or keep long output, instead of /tmp or the repository.\n", scratch)
	}
	sb.WriteString("\n")
	sb.WriteString(d.Body)
	for _, s := range d.Skills {
		if body := k.Body(s); body != "" {
			sb.WriteString("\n\n" + body)
		}
	}
	if r := k.RepoInstructions(); r != "" {
		sb.WriteString("\n" + strings.TrimRight(r, "\n"))
	}
	sb.WriteString("\n\n" + subagentRules)
	return sb.String()
}

func ForkPrompt(main string) string {
	return main + "\n\n<fork>\nYou are now a fork: a copy of Waffle with this conversation so far, sent off with the task in the next message. The rules above about talking to the user while you work, sending agents and saving memory do not apply to you; these do.\n\n" + subagentRules + "\n</fork>"
}

const subagentRules = `You are working for Waffle, the main agent in the user's terminal, which handed you this task. You run in auto mode: there are no permission prompts, and a guard checks every action; if it blocks one, do not work around it, say so in your report.

You cannot ask anything or start agents of your own. If the task is unclear, take its most useful reading and say what you assumed. Skills may be written for another harness: map their tool names to yours (Read is read, Bash is bash, and so on), and skip any step that needs a tool you do not have.

Nobody reads your messages between tool calls, so work without commentary. Your final message is the only thing Waffle receives: make it complete and self-contained. Lead with the answer, point to code as path:line, quote only the lines that matter, and say what you did not check or could not find. Never invent results. Keep it plain, warm and terse, with no greeting, filler or recap of the task. Waffle passes your words on to the user, so write it the way a person would: short plain sentences, no emoji, no em or en dashes, no "it's not X, it's Y" contrasts.`
