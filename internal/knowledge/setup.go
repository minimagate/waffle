package knowledge

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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
	var sb strings.Builder
	sb.WriteString("Set this repository up for Waffle. ")
	if len(made) > 0 {
		sb.WriteString("Waffle already created " + strings.Join(made, ", ") + "; ")
	} else {
		sb.WriteString(".waffle/ is already in place; ")
	}
	sb.WriteString("leave .waffle alone. Your part is WAFFLE.md at the repository root: the instructions every Waffle session here reads first.\n\n")
	sb.WriteString("1. Explore before you write: the README, build and package files, the folder layout, how to build, test, lint and run, and the recent git history for conventions. Run the commands you will list if they are quick and safe, so they are verified.\n")
	var other, waffle bool
	for _, d := range k.RepoDocs {
		if d.File == "WAFFLE.md" {
			waffle = true
		} else {
			other = true
			sb.WriteString("2. Waffle also reads " + d.File + ", and it comes first. Read it, and put in WAFFLE.md only what it misses or what is specific to working with Waffle; never repeat it. If it already covers everything, write a short WAFFLE.md that says so and adds nothing else.\n")
		}
	}
	if !other {
		sb.WriteString("2. There is no AGENTS.md or CLAUDE.md, so WAFFLE.md is the whole guide.\n")
	}
	if waffle {
		sb.WriteString("3. WAFFLE.md exists: improve it in place, keep what is still true, and fix what is not.\n")
	} else {
		sb.WriteString("3. Create WAFFLE.md.\n")
	}
	sb.WriteString("4. Keep it short, about 60 lines at most: what the project is in two sentences, the exact commands that matter, the layout in a few lines, conventions that are not obvious from the code, and known pitfalls. Facts only, no generic advice. Every session reads it and picks up its style, so write it the way a person would: short plain sentences, no emoji, no em or en dashes, no \"it's not X, it's Y\" contrasts.\n")
	sb.WriteString("5. If a task that repeats here deserves a /command or a project agent in .waffle/, suggest it in one line of your reply, not in WAFFLE.md; do not create it.\n\n")
	sb.WriteString("End with what you wrote, in a few lines.")
	return sb.String()
}
