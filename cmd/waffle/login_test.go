package main

import (
	"errors"
	"testing"
)

func TestSubcommandsNeedTheirExactShape(t *testing.T) {
	t.Setenv("WAFFLE_HOME", t.TempDir())
	for _, args := range [][]string{
		{"login", "page", "is", "broken"},
		{"login", "page"},
		{"logout"},
		{"logout", "of", "the", "app"},
		{"mcp", "servers", "keep", "failing"},
		{"mcp", "login"},
		{"fix", "the", "login"},
	} {
		if _, err := subcommand(args); !errors.Is(err, errNoSubcommand) {
			t.Errorf("%q should be a prompt", args)
		}
	}
	for _, args := range [][]string{{"logout", "anthropic"}, {"logout", "exa"}, {"mcp", "list"}, {"mcp", "logout", "x"}} {
		if _, err := subcommand(args); err != nil {
			t.Errorf("%q should be a subcommand: %v", args, err)
		}
	}
}
