package knowledge

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/prompt"
)

const repoConfig = `# Waffle settings for this repository, shared with everyone who works on it.
# A repository can only tighten the guard; everything else lives in ~/.waffle/config.toml.

[guard]
# Commands that never run here, as patterns, such as "bin/deploy*".
deny = []
# What the guard's judge must block here, in plain words.
block = []

# Beside this file, as in ~/.waffle:
#   skills/<name>/SKILL.md    skills for this repository
#   agents/<name>.md          agents for this repository, called with @name
#   commands/<name>.md        prompts that become /name; $ARGUMENTS takes the rest of the line
`

func (k *Knowledge) SetUp() ([]string, string, error) {
	root := k.Repo.Checkout()
	if root == "" {
		return nil, "", errors.New("/waffle sets up a git repository; run it inside one")
	}
	dir := config.RepoDir(root)
	var made []string
	for _, sub := range []string{"skills", "agents", "commands"} {
		p := filepath.Join(dir, sub)
		if _, err := os.Stat(p); err == nil {
			continue
		}
		if err := os.MkdirAll(p, 0o755); err != nil {
			return made, "", err
		}
		made = append(made, ".waffle/"+sub+"/")
	}
	cfg := filepath.Join(dir, "config.toml")
	if _, err := os.Stat(cfg); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(cfg, []byte(repoConfig), 0o644); err != nil {
			return made, "", err
		}
		made = append(made, ".waffle/config.toml")
	}
	var docs []string
	for _, name := range instructionFiles {
		if _, err := os.Stat(filepath.Join(root, name)); err == nil {
			docs = append(docs, name)
		}
	}
	return made, prompt.Setup(made, docs), nil
}
