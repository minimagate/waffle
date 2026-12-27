package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/minimagate/waffle/internal/config"
	"github.com/minimagate/waffle/internal/hook"
)

const rexRule = `-- Written by "waffle -setup rex". Waffle reports "waffle -r <session>" with the
-- Program Resume Protocol, and this rule lets Rex bring it back after a restart.
rex.set("resume.trust.waffle", { command = { "waffle", "-r", rex.match.name } })
`

const rexRequire = `require("waffle") -- Waffle's resume rule, from "waffle -setup rex"`

const rexSkill = `---
name: rex
description: Use the rex CLI to manage Rex sessions, open tabs, arrange panes, run commands, inspect terminal output, and control connected Rex apps.
---

Run ` + "`rex __internal skill --feature-session-naming=false`" + ` and follow the guide it prints. The guide comes from
the installed Rex CLI, so it describes the commands available in that version.

If the command fails, the installed Rex version predates the guide. Start with
` + "`rex whoami --json`" + `, then use ` + "`rex --help`" + ` and ` + "`rex COMMAND --help`" + `.
`

const rexHook = "[ -z \"$REX_BLOCK\" ] || rex __internal session-start --agent waffle --feature-session-naming=false 2>/dev/null || true"

func setUp(name string) int {
	if name == "defaults" {
		if err := installHome(); err != nil {
			fmt.Fprintln(os.Stderr, "waffle:", err)
			return 1
		}
		return 0
	}
	if name != "rex" {
		fmt.Fprintf(os.Stderr, "waffle: nothing to set up called %q; there is defaults and rex\n", name)
		return 2
	}
	done, err := setUpRex(rexConfigDir(), config.Dir(), config.HooksPath())
	for _, d := range done {
		fmt.Println("waffle:", d)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 1
	}
	if len(done) == 0 {
		fmt.Println("waffle: Rex is already set up")
	}
	if path, err := exec.LookPath("rex"); err == nil {
		if out, err := exec.Command(path, "config", "reload").CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "waffle: rex config reload: %s\n", strings.TrimSpace(string(out)))
		}
	}
	return 0
}

func rexConfigDir() string {
	if f := os.Getenv("REX_CONFIG"); f != "" {
		return filepath.Dir(config.Expand(f))
	}
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "rex")
	}
	return filepath.Join(config.Home(), ".config", "rex")
}

func setUpRex(rexDir, home, hooks string) ([]string, error) {
	var done []string
	rule := filepath.Join(rexDir, "waffle.lua")
	if !fileHas(rule, "resume.trust.waffle") {
		if err := writeFile(rule, rexRule); err != nil {
			return done, err
		}
		done = append(done, "wrote the resume rule to "+rule)
	}
	init := filepath.Join(rexDir, "init.lua")
	if !fileHas(init, `require("waffle")`) {
		if err := appendFile(init, rexRequire+"\n"); err != nil {
			return done, err
		}
		done = append(done, "loaded it from "+init)
	}
	skill := filepath.Join(home, "skills", "rex", "SKILL.md")
	if _, err := os.Stat(skill); os.IsNotExist(err) {
		if err := writeFile(skill, rexSkill); err != nil {
			return done, err
		}
		done = append(done, "added the rex skill at "+skill)
	}
	added, err := hook.Add(hooks, hook.SessionStart, rexHook)
	if err != nil {
		return done, err
	}
	if added {
		done = append(done, "added a SessionStart hook that briefs Waffle on its Rex pane to "+hooks)
	}
	return done, nil
}

func fileHas(path, text string) bool {
	b, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(b), text)
}

func writeFile(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(text), 0o644)
}

func appendFile(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		text = "\n" + text
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
