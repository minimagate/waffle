package knowledge

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Command struct {
	Name        string
	Description string
	Body        string
	File        string
}

func loadCommands(root, repoRoot string) map[string]Command {
	out := map[string]Command{}
	for _, dir := range []string{filepath.Join(root, "commands"), filepath.Join(repoRoot, ".waffle", "commands")} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			meta, body := Frontmatter(string(b))
			name := strings.TrimSuffix(filepath.Base(f), ".md")
			desc := meta["description"]
			if desc == "" {
				desc = firstLine(body)
			}
			out[name] = Command{Name: name, Description: desc, Body: strings.TrimSpace(body), File: f}
		}
	}
	return out
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}

func (k *Knowledge) Commands() []Command {
	var out []Command
	for _, c := range k.commands {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (k *Knowledge) Expand(text string) (string, bool) {
	t := strings.TrimSpace(text)
	if !strings.HasPrefix(t, "/") {
		return text, false
	}
	name, args, _ := strings.Cut(t[1:], " ")
	c, ok := k.commands[name]
	if !ok {
		return text, false
	}
	args = strings.TrimSpace(args)
	if strings.Contains(c.Body, "$ARGUMENTS") {
		return strings.ReplaceAll(c.Body, "$ARGUMENTS", args), true
	}
	if args != "" {
		return c.Body + "\n\n" + args, true
	}
	return c.Body, true
}
