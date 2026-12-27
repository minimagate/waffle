package config

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/minimagate/waffle"
)

func InstallHome(dir string) ([]string, error) {
	var files []string
	if err := fs.WalkDir(waffle.Home, "home", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, strings.TrimPrefix(name, "home/"))
		}
		return err
	}); err != nil {
		return nil, err
	}
	var wrote []string
	present := map[string]bool{}
	for _, f := range files {
		u := unit(f)
		if _, seen := present[u]; !seen {
			_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(u)))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return wrote, err
			}
			present[u] = err == nil
		}
		if present[u] {
			continue
		}
		if err := writeHomeFile(dir, f); err != nil {
			return wrote, err
		}
		if !slices.Contains(wrote, u) {
			wrote = append(wrote, u)
		}
	}
	return wrote, nil
}

func writeHomeFile(dir, file string) error {
	b, err := waffle.Home.ReadFile("home/" + file)
	if err != nil {
		return err
	}
	dst := filepath.Join(dir, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if path.Base(path.Dir(file)) == "scripts" {
		mode = 0o755
	}
	return os.WriteFile(dst, b, mode)
}

func unit(file string) string {
	if parts := strings.SplitN(file, "/", 3); parts[0] == "skills" && len(parts) == 3 {
		return parts[0] + "/" + parts[1]
	}
	return file
}

func NeedsHome() bool {
	_, err := os.Lstat(Path())
	return errors.Is(err, os.ErrNotExist)
}
