package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

var legacyAliases = map[string]string{"butter": FastModel, "caramel": MainModel, "maple": "strong"}

func LegacyAlias(name string) string {
	if a, ok := legacyAliases[strings.ToLower(strings.TrimSpace(name))]; ok {
		return a
	}
	return name
}

func LegacyPath() string { return filepath.Join(Dir(), "config.toml") }

var (
	sectionLine   = regexp.MustCompile(`^\s*\[\s*([^\]]+?)\s*\]\s*(#.*)?$`)
	legacyValue   = regexp.MustCompile(`^(\s*(judge|fallback|model)\s*=\s*)["'](butter|caramel|maple)["']`)
	legacyKey     = regexp.MustCompile(`^(\s*)["']?(butter|caramel|maple)["']?(\s*=)`)
	legacyOverlay = regexp.MustCompile(`^(\s*)\[\s*models\s*\.`)
)

func Migrate() (string, error) {
	if _, err := os.Lstat(Path()); !errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	b, err := os.ReadFile(LegacyPath())
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	out := MigrateText(string(b))
	var check rawConfig
	if _, err := toml.Decode(out, &check); err != nil {
		return "", fmt.Errorf("could not move %s to %s (%v); see the 2.0.0 notes in the changelog", LegacyPath(), Path(), err)
	}
	if err := os.WriteFile(Path(), []byte(out), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(LegacyPath(), LegacyPath()+".1x"); err != nil {
		return "", err
	}
	return fmt.Sprintf("moved %s to %s: tiers are now models (caramel is main, butter fast, maple strong); the old file is %s.1x", LegacyPath(), Path(), LegacyPath()), nil
}

func MigrateText(s string) string {
	lines := strings.Split(s, "\n")
	var out []string
	section := ""
	opencode, hasHeader := false, false
	judgeAt, hasAPI := -1, false
	flush := func() {
		if judgeAt >= 0 && !hasAPI {
			out = append(out[:judgeAt+1], append([]string{`judge_api = "decisions"`}, out[judgeAt+1:]...)...)
		}
		judgeAt, hasAPI = -1, false
		if opencode && !hasHeader {
			at := len(out)
			for at > 0 && strings.TrimSpace(out[at-1]) == "" {
				at--
			}
			out = append(out[:at], append([]string{`session_header = "x-opencode-session"`}, out[at:]...)...)
		}
		opencode, hasHeader = false, false
	}
	for _, l := range lines {
		if m := sectionLine.FindStringSubmatch(strings.TrimSuffix(l, "\r")); m != nil && !strings.HasPrefix(strings.TrimSpace(l), "[[") {
			flush()
			section = m[1]
			switch {
			case section == "tiers":
				l = strings.Replace(l, "tiers", "models", 1)
			case section == "models":
				l = strings.Replace(l, "models", "model_info", 1)
			case legacyOverlay.MatchString(l):
				l = legacyOverlay.ReplaceAllString(l, "${1}[model_info.")
			}
			out = append(out, l)
			continue
		}
		if section == "tiers" {
			l = legacyKey.ReplaceAllStringFunc(l, func(k string) string {
				p := legacyKey.FindStringSubmatch(k)
				return p[1] + legacyAliases[p[2]] + p[3]
			})
		}
		if section == "guard" || section == "compact" {
			l = legacyValue.ReplaceAllStringFunc(l, func(v string) string {
				p := legacyValue.FindStringSubmatch(v)
				return p[1] + `"` + legacyAliases[p[3]] + `"`
			})
		}
		if section == "guard" {
			t := strings.TrimSpace(l)
			if strings.HasPrefix(t, "judge_api") {
				hasAPI = true
			} else if strings.HasPrefix(t, "judge") && strings.Contains(t, "=") && !strings.HasPrefix(t, "#") {
				judgeAt = len(out)
			}
		}
		if strings.HasPrefix(section, "providers.") {
			t := strings.TrimSpace(l)
			if strings.HasPrefix(t, "base_url") && strings.Contains(t, "opencode.ai") {
				opencode = true
			}
			if strings.HasPrefix(t, "session_header") {
				hasHeader = true
			}
		}
		out = append(out, l)
	}
	flush()
	return strings.Join(out, "\n")
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
