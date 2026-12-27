package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetModelKeepsTheFileValid(t *testing.T) {
	t.Setenv("WAFFLE_HOME", t.TempDir())
	cases := map[string]string{
		"comment after header": "# mine\n[models]  # aliases\nmain = \"a/b\"\n\n[guard]\njudge = \"off\"\n",
		"spaced header":        "[ models ]\n\"main\" = \"a/b\"\n",
		"no section":           "[guard]\njudge = \"off\"\n",
		"crlf":                 "[models]\r\nmain = \"a/b\"\r\n",
	}
	for name, in := range cases {
		if err := os.WriteFile(Path(), []byte(in), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := SetModel("main", "x/y"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := SetModel("fast", "x/z"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		cfg, err := Load("")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if cfg.Models["main"] != "x/y" || cfg.Models["fast"] != "x/z" {
			t.Errorf("%s: %v", name, cfg.Models)
		}
		b, _ := os.ReadFile(Path())
		headers := 0
		for _, l := range strings.Split(string(b), "\n") {
			if modelsHeader.MatchString(strings.TrimSuffix(l, "\r")) {
				headers++
			}
		}
		if headers != 1 {
			t.Errorf("%s: %d [models] sections:\n%s", name, headers, b)
		}
		if err := UnsetModel("fast"); err != nil {
			t.Fatal(err)
		}
		if cfg, _ = Load(""); cfg.Models["fast"] != "" {
			t.Errorf("%s: fast still set: %v", name, cfg.Models)
		}
	}
}

func TestSetModelRefusesWhatItCannotEdit(t *testing.T) {
	t.Setenv("WAFFLE_HOME", t.TempDir())
	in := "models = { main = \"a/b\" }\n"
	if err := os.WriteFile(Path(), []byte(in), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetModel("main", "x/y"); err == nil {
		t.Fatal("expected an error for an inline table")
	}
	if b, _ := os.ReadFile(Path()); string(b) != in {
		t.Errorf("file changed: %q", b)
	}
}

func TestSetModelKeepsALinkedSettingsFile(t *testing.T) {
	t.Setenv("WAFFLE_HOME", t.TempDir())
	real := filepath.Join(t.TempDir(), "settings.toml")
	if err := os.WriteFile(real, []byte("[models]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, Path()); err != nil {
		t.Fatal(err)
	}
	if err := SetModel("main", "x/y"); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Lstat(Path()); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link was replaced by a file")
	}
	if b, _ := os.ReadFile(real); !strings.Contains(string(b), `main = "x/y"`) {
		t.Fatalf("target not updated: %s", b)
	}
}
