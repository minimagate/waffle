package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
)

type mcpJSONServer struct {
	Type    string            `json:"type"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
}

func readMCPJSON(path, origin string, warnings *[]string) map[string]MCP {
	b, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			*warnings = append(*warnings, fmt.Sprintf("%s: %v", path, err))
		}
		return nil
	}
	var f struct {
		MCPServers map[string]mcpJSONServer `json:"mcpServers"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		*warnings = append(*warnings, fmt.Sprintf("%s: %v", path, err))
		return nil
	}
	out := map[string]MCP{}
	names := make([]string, 0, len(f.MCPServers))
	for n := range f.MCPServers {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		s := f.MCPServers[n]
		m := MCP{Env: s.Env, Headers: s.Headers, Origin: origin}
		switch {
		case s.URL != "" && (s.Type == "" || s.Type == "http" || s.Type == "streamable-http" || s.Type == "sse"):
			m.URL = s.URL
		case s.Command != "":
			m.Command = append([]string{s.Command}, s.Args...)
		default:
			*warnings = append(*warnings, fmt.Sprintf("%s: server %q has neither command nor url", path, n))
			continue
		}
		out[n] = m
	}
	return out
}

var varRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(:-([^}]*))?\}`)

func ExpandVars(s string) (string, bool) {
	ok := true
	out := varRef.ReplaceAllStringFunc(s, func(ref string) string {
		m := varRef.FindStringSubmatch(ref)
		if v := os.Getenv(m[1]); v != "" {
			return v
		}
		if m[2] != "" {
			return m[3]
		}
		ok = false
		return ""
	})
	return out, ok
}
