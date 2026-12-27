package knowledge

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/prompt"
)

const repoConfig = `# Waffle settings for this repository, shared with everyone who works on it.
# A repository can tighten the guard and prepare worktrees; everything else lives in ~/.waffle/settings.toml.

[guard]
# Commands that never run here, as patterns, such as "bin/deploy*".
deny = []
# What the guard's judge must block here, in plain words.
block = []

[worktree]
# Files and folders a new worktree in .waffle/worktrees/ copies from this checkout, such as ".env".
copy = []

# Waffle keeps its live sessions in active/ and its worktrees in worktrees/, both left out of git.
# Beside this file, as in ~/.waffle:
#   skills/<name>/SKILL.md    skills for this repository
#   agents/<name>.md          agents for this repository, called with @name
#   commands/<name>.md        prompts that become /name; $ARGUMENTS takes the rest of the line
`

func (k *Knowledge) SetUp() ([]string, string, error) {
	root := k.Repo.Checkout()
	if root == "" {
		return nil, "", errors.New("/init sets up a git repository; run it inside one")
	}
	dir := config.RepoDir(root)
	for _, p := range []string{dir, filepath.Join(dir, "settings.toml"), filepath.Join(dir, "skills"), filepath.Join(dir, "agents"), filepath.Join(dir, "commands")} {
		if st, err := os.Lstat(p); err == nil && st.Mode()&os.ModeSymlink != 0 {
			return nil, "", fmt.Errorf("%s is a symlink; /init writes only inside the repository", p)
		}
	}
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
	cfg := filepath.Join(dir, "settings.toml")
	if _, err := os.Stat(cfg); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(cfg, []byte(repoConfig), 0o644); err != nil {
			return made, "", err
		}
		made = append(made, ".waffle/settings.toml")
	}
	var docs []string
	for _, name := range instructionFiles {
		if _, err := os.Stat(filepath.Join(root, name)); err == nil {
			docs = append(docs, name)
		}
	}
	return made, prompt.Setup(made, docs), nil
}
