package knowledge

import (
	"github.com/minimagate/waffle/internal/config"

	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

type Command struct {
	Name        string
	Description string
	Body        string
}

func loadCommands(root, repoRoot string) map[string]Command {
	out := map[string]Command{}
	var dirs []string
	if root != "" {
		dirs = append(dirs, filepath.Join(root, "commands"))
	}
	if dir := config.RepoDir(repoRoot); dir != "" {
		dirs = append(dirs, filepath.Join(dir, "commands"))
	}
	for _, dir := range dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
		for _, f := range files {
			b, err := config.ReadOwn(f, repoRoot)
			if err != nil {
				continue
			}
			meta, body := Frontmatter(string(b))
			name := strings.TrimSuffix(filepath.Base(f), ".md")
			desc := meta["description"]
			if desc == "" {
				desc = firstLine(body)
			}
			out[name] = Command{Name: name, Description: desc, Body: strings.TrimSpace(body)}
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
	name, args := t[1:], ""
	if i := strings.IndexFunc(name, unicode.IsSpace); i >= 0 {
		name, args = name[:i], name[i+1:]
	}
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
