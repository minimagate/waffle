package knowledge

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/michelangelogubinelli/waffle/internal/prompt"
)

const repoConfig = `# Waffle settings for this repository, shared with everyone who works on it.
# A repository can only tighten the guard; everything else lives in ~/.config/waffle/config.toml.

[guard]
# Commands that never run here, as patterns, such as "bin/deploy*".
deny = []
# What the guard's judge must block here, in plain words.
block = []

# Next to this file:
#   agents/<name>.md          agents for this repository, called with @name
#   commands/<name>.md        prompts that become /name; $ARGUMENTS takes the rest of the line
#   skills/<name>/SKILL.md    skills for this repository
`

func Scaffold(root string) ([]string, error) {
	if root == "" {
		return nil, errors.New("no repository here")
	}
	dir := filepath.Join(root, ".waffle")
	var made []string
	for _, sub := range []string{"agents", "commands", "skills"} {
		p := filepath.Join(dir, sub)
		if _, err := os.Stat(p); err == nil {
			continue
		}
		if err := os.MkdirAll(p, 0o755); err != nil {
			return made, err
		}
		made = append(made, ".waffle/"+sub+"/")
	}
	cfg := filepath.Join(dir, "config.toml")
	if _, err := os.Stat(cfg); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(cfg, []byte(repoConfig), 0o644); err != nil {
			return made, err
		}
		made = append(made, ".waffle/config.toml")
	}
	return made, nil
}

func (k *Knowledge) SetupPrompt(made []string) string {
	var others []string
	hasWaffle := false
	for _, d := range k.RepoDocs {
		if d.File == "WAFFLE.md" {
			hasWaffle = true
		} else {
			others = append(others, d.File)
		}
	}
	return prompt.Setup(made, others, hasWaffle)
}
