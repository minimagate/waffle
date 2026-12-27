package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/minimagate/waffle/internal/config"
)

func ensureHome() error {
	msg, err := config.Migrate()
	if err != nil {
		return err
	}
	if msg != "" {
		fmt.Fprintln(os.Stderr, "waffle: "+msg)
	}
	if config.NeedsHome() {
		return installHome()
	}
	return nil
}

func installHome() error {
	wrote, err := config.InstallHome(config.Dir())
	if len(wrote) > 0 {
		fmt.Fprintf(os.Stderr, "waffle: added to %s: %s\n", shortHome(config.Dir()), strings.Join(wrote, ", "))
	} else if err == nil {
		fmt.Fprintf(os.Stderr, "waffle: %s already has every default file\n", shortHome(config.Dir()))
	}
	return err
}

func shortHome(p string) string {
	if h := config.Home(); h != "" && strings.HasPrefix(p, h+string(os.PathSeparator)) {
		return "~" + p[len(h):]
	}
	return p
}
