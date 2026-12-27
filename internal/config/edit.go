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

var modelsHeader = regexp.MustCompile(`^\s*\[\s*models\s*\]\s*(#.*)?$`)

func SetModel(alias, slug string) error {
	return editModels(alias, fmt.Sprintf("%s = %q", alias, slug))
}

func UnsetModel(alias string) error {
	return editModels(alias, "")
}

func editModels(alias, line string) error {
	b, err := os.ReadFile(Path())
	if errors.Is(err, os.ErrNotExist) {
		if _, err := InstallHome(Dir()); err != nil {
			return err
		}
		b, err = os.ReadFile(Path())
	}
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	start := -1
	for i, l := range lines {
		if modelsHeader.MatchString(strings.TrimSuffix(l, "\r")) {
			start = i
			break
		}
	}
	if start < 0 {
		if line == "" {
			return nil
		}
		lines = append(lines, "", "[models]", line)
	} else {
		end := len(lines)
		for i := start + 1; i < len(lines); i++ {
			if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") {
				end = i
				break
			}
		}
		found := -1
		for i := start + 1; i < end; i++ {
			k, _, ok := strings.Cut(strings.TrimSpace(lines[i]), "=")
			if ok && strings.Trim(strings.TrimSpace(k), `"'`) == alias {
				found = i
				break
			}
		}
		switch {
		case found >= 0 && line == "":
			lines = append(lines[:found], lines[found+1:]...)
		case found >= 0:
			lines[found] = line
		case line != "":
			at := start + 1
			for i := start + 1; i < end; i++ {
				if t := strings.TrimSpace(lines[i]); t != "" && !strings.HasPrefix(t, "#") {
					at = i + 1
				}
			}
			lines = append(lines[:at], append([]string{line}, lines[at:]...)...)
		}
	}
	out := strings.Join(lines, "\n")
	var check Config
	if _, err := toml.Decode(out, &check); err != nil {
		return fmt.Errorf("could not set models.%s in %s (%v); set it there by hand", alias, Path(), err)
	}
	if line != "" && check.Models[alias] == "" {
		return fmt.Errorf("could not set models.%s in %s; set it there by hand", alias, Path())
	}
	target := Path()
	if real, err := filepath.EvalSymlinks(target); err == nil {
		target = real
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".settings-*.toml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(out); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if st, err := os.Stat(target); err == nil {
		_ = os.Chmod(f.Name(), st.Mode().Perm())
	}
	return os.Rename(f.Name(), target)
}
