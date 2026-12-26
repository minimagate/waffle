package tui

import (
	"fmt"
	"os"

	"github.com/michelangelogubinelli/waffle/internal/turn"
)

type Options struct {
	Warnings []string
	Version  string
	Cwd      string
	Resumed  bool
	DataDir  string
}

func Run(eng *turn.Engine, opt Options) int {
	fmt.Fprintln(os.Stderr, "waffle: the TUI is not built yet; use -p")
	return 2
}
